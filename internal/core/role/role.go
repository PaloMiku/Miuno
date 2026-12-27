/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package role implements the roles of the instance.
//
// The upstream implementation lives in the RoleService and in the
// RoleEntityService (packages/backend/src/core). This port brings the roles of
// the instance over, together with the accounts that hold them and the notes
// they collect.
package role

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/fanout"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/core/policy"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// Service holds the roles of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
	users   *user.Service
	// timelines holds the timelines of the roles.
	//
	// The store of the process is the one of the instance of one node, and
	// the store of the Redis is the one of an instance whose nodes share
	// their timelines. The service holds the store, so the instance of the
	// composition root decides which of the two it is.
	timelines fanout.TimelineStore
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{pool: pool, queries: queries, cfg: cfg, users: user.NewService(pool, queries, cfg), timelines: fanout.Default}
}

// WithTimelines returns the service that keeps its timelines in the given
// store.
//
// The store of the process is the one of an instance of one node, and the
// store of the Redis is the one of an instance whose nodes share them.
func (s *Service) WithTimelines(store fanout.TimelineStore) *Service {
	if store == nil {
		return s
	}
	s.timelines = store
	return s
}

// List returns the roles that everybody may see.
//
// The rules are the ones of the upstream roles/list endpoint: a role has to be
// public and explorable.
func (s *Service) List(ctx context.Context) ([]*sqlc.Role, error) {
	rows, err := s.queries.RolePublicList(ctx)
	if err != nil {
		return nil, fmt.Errorf("role: read the roles: %w", err)
	}

	out := make([]*sqlc.Role, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// FindPublic returns the role with the given identifier, when everybody may
// see it.
//
// It returns nil when there is no such role.
func (s *Service) FindPublic(ctx context.Context, id string) (*sqlc.Role, error) {
	r, err := s.queries.RolePublicOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("role: look up the role: %w", err)
	}
	return &r, nil
}

// Assignment is a row of the role_assignment table.
//
// It holds the account that holds a role.
type Assignment struct {
	// ID is the identifier of the assignment.
	ID string `db:"id"`
	// RoleID is the identifier of the role.
	RoleID string `db:"roleId"`
	// UserID is the identifier of the account that holds the role.
	UserID string `db:"userId"`
	// ExpiresAt is the moment the assignment ends.
	ExpiresAt *time.Time `db:"expiresAt"`
}

// assignmentOf renders a row of the role_assignment table in the form the
// endpoints read.
func assignmentOf(row sqlc.RoleAssignment) *Assignment {
	a := &Assignment{ID: row.ID, RoleID: row.RoleID, UserID: row.UserID}
	if sqlc.HasMoment(row.ExpiresAt) {
		expiresAt := sqlc.Moment(row.ExpiresAt)
		a.ExpiresAt = &expiresAt
	}
	return a
}

// UsersOptions describes a list of the accounts of a role.
type UsersOptions struct {
	// Limit is the number of accounts the list holds.
	Limit int
	// SinceID is the identifier of the newest row of the list.
	SinceID *string
	// UntilID is the identifier of the oldest row of the list.
	UntilID *string
}

// Users returns the accounts that hold a role.
//
// The rules are the ones of the upstream roles/users endpoint: the role has to
// be public and explorable, and the assignments that ended stay out of the
// list.
func (s *Service) Users(ctx context.Context, r *sqlc.Role, opts UsersOptions) ([]*Assignment, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}

	rows, err := s.queries.RoleAssignmentsDesc(ctx, sqlc.RoleAssignmentsDescParams{
		RoleID:  r.ID,
		Now:     sqlc.Now(),
		SinceID: opts.SinceID,
		UntilID: opts.UntilID,
		Limit:   int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("role: read the accounts of the role: %w", err)
	}

	out := make([]*Assignment, 0, len(rows))
	for _, row := range rows {
		out = append(out, assignmentOf(row))
	}
	return out, nil
}

// NotesOptions describes a list of the notes of a role.
type NotesOptions struct {
	// Limit is the number of notes the list holds.
	Limit int
	// SinceID is the identifier of the newest note of the list.
	SinceID *string
	// UntilID is the identifier of the oldest note of the list.
	UntilID *string
}

// Notes returns the notes of a role.
//
// The rules are the ones of the upstream roles/notes endpoint: the list holds
// the notes that the role collected, and the notes the caller may not see stay
// out of it.
func (s *Service) Notes(ctx context.Context, r *sqlc.Role, me *sqlc.User, opts NotesOptions) ([]*sqlc.Note, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}

	ids := s.timelines.Get(TimelineOf(r.ID), opts.UntilID, opts.SinceID)
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > limit {
		ids = ids[:limit]
	}

	none, local := false, false
	if me == nil {
		var err error
		none, local, err = notequery.VisitorFlags(ctx, s.pool)
		if err != nil {
			return nil, err
		}
	}

	muted, err := s.mutedChannels(ctx, me)
	if err != nil {
		return nil, err
	}
	if muted == nil {
		muted = []string{}
	}

	rows, err := s.queries.NotesOfIDsWithMutedChannels(ctx, sqlc.NotesOfIDsWithMutedChannelsParams{
		IDs:           ids,
		PublicOnly:    true,
		MeID:          notequery.MeID(me),
		VisitorNone:   none,
		VisitorLocal:  local,
		MutedChannels: muted,
		Limit:         int32(len(ids)),
	})
	if err != nil {
		return nil, err
	}

	notes := make([]*sqlc.Note, 0, len(rows))
	for i := range rows {
		notes = append(notes, &rows[i])
	}

	// The list holds the notes from the newest one to the oldest one.
	order := map[string]int{}
	for i, id := range ids {
		order[id] = i
	}
	sort.SliceStable(notes, func(i, j int) bool {
		return order[notes[i].ID] < order[notes[j].ID]
	})

	return notes, nil
}

// AddNote lets a note join the timelines of the roles of its author.
//
// The rules are the ones of the upstream RoleService.addNoteToRoleTimeline:
// only public notes join the timeline of a role, and only the roles that are
// public and explorable hold a timeline of their own.
func (s *Service) AddNote(ctx context.Context, n *sqlc.Note, author *sqlc.User) error {
	if n.Visibility != "public" {
		return nil
	}

	roles, err := s.users.Roles(ctx, author.ID)
	if err != nil {
		return err
	}

	for _, r := range roles {
		if !r.IsPublic || !r.IsExplorable {
			continue
		}
		s.timelines.Push(TimelineOf(r.ID), n.ID, fanout.RoleMaxlen)
	}
	return nil
}

// RolesOf returns the roles of an account.
//
// The rules are the ones of the upstream RoleService.getUserRoles: the roles
// that are assigned by hand and the conditional roles whose condition holds
// for the account are returned as well.
func (s *Service) RolesOf(ctx context.Context, userID string) ([]user.Role, error) {
	return s.users.Roles(ctx, userID)
}

// Pack renders a role in the packed form that the API returns.
//
// The rules are the ones of the upstream RoleEntityService.pack.
func (s *Service) Pack(ctx context.Context, r *sqlc.Role) (map[string]any, error) {
	if r == nil {
		return nil, errors.New("role: cannot pack a missing role")
	}

	createdAt, err := mid.ParseAID(r.ID)
	if err != nil {
		return nil, fmt.Errorf("role: read the creation time: %w", err)
	}

	usersCount, err := s.UsersCount(ctx, r.ID)
	if err != nil {
		return nil, err
	}

	condFormula, err := sqlc.JSONObject(r.CondFormula)
	if err != nil {
		return nil, fmt.Errorf("role: read the condition of the role: %w", err)
	}
	policies, err := sqlc.JSONObject(r.Policies)
	if err != nil {
		return nil, fmt.Errorf("role: read the policies of the role: %w", err)
	}

	return map[string]any{
		"id":                              r.ID,
		"createdAt":                       isoString(createdAt),
		"updatedAt":                       isoString(sqlc.Moment(r.UpdatedAt)),
		"name":                            r.Name,
		"description":                     r.Description,
		"color":                           r.Color,
		"iconUrl":                         r.IconURL,
		"target":                          r.Target,
		"condFormula":                     condFormula,
		"isPublic":                        r.IsPublic,
		"isAdministrator":                 user.IsAdministratorRole(*r),
		"isModerator":                     user.IsModeratorRole(*r, false),
		"isExplorable":                    r.IsExplorable,
		"asBadge":                         r.AsBadge,
		"preserveAssignmentOnMoveAccount": r.PreserveAssignmentOnMoveAccount,
		"canEditMembersByModerator":       r.CanEditMembersByModerator,
		"displayOrder":                    r.DisplayOrder,
		"policies":                        packedPolicies(policies),
		"usersCount":                      usersCount,
	}, nil
}

// UsersCount returns the number of the accounts that hold a role.
func (s *Service) UsersCount(ctx context.Context, roleID string) (int, error) {
	count, err := s.queries.RoleUsersCount(ctx, sqlc.RoleUsersCountParams{
		RoleID: roleID,
		Now:    sqlc.Now(),
	})
	if err != nil {
		return 0, fmt.Errorf("role: count the accounts of the role: %w", err)
	}
	return int(count), nil
}

// TimelineOf returns the name of the timeline of a role.
//
// The upstream backend names it the same way.
func TimelineOf(roleID string) string {
	return "roleTimeline:" + roleID
}

// packedPolicies renders the policies of a role.
//
// The rules are the ones of the upstream RoleEntityService.pack: the policies
// the role does not hold take the value of the instance, and every policy
// holds whether it is the default one.
func packedPolicies(policies map[string]any) map[string]any {
	out := map[string]any{}

	for name, value := range policy.Filter(policies) {
		out[name] = policyEntry(value)
	}

	for name, value := range policy.Default {
		if _, ok := out[name]; ok {
			continue
		}
		out[name] = map[string]any{
			"useDefault": true,
			"priority":   0,
			"value":      value,
		}
	}

	return out
}

// policyEntry renders one policy of a role.
func policyEntry(value any) map[string]any {
	out := map[string]any{
		"useDefault": false,
		"priority":   0,
		"value":      value,
	}

	if obj, ok := value.(map[string]any); ok {
		if inner, ok := obj["value"]; ok {
			out["value"] = inner
		}
		if useDefault, ok := obj["useDefault"].(bool); ok {
			out["useDefault"] = useDefault
		}
		if priority, ok := obj["priority"].(float64); ok {
			out["priority"] = priority
		}
	}

	return out
}

// mutedChannels returns the identifiers of the channels the caller muted.
func (s *Service) mutedChannels(ctx context.Context, me *sqlc.User) ([]string, error) {
	if me == nil {
		return nil, nil
	}

	out, err := s.queries.RoleMutedChannelIDs(ctx, sqlc.RoleMutedChannelIDsParams{
		UserID: me.ID,
		Now:    sqlc.Now(),
	})
	if err != nil {
		return nil, fmt.Errorf("role: read the muted channels: %w", err)
	}
	return out, nil
}

// isoString renders a time the way the JavaScript toISOString does.
func isoString(t time.Time) string {
	return t.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}

// momentAt returns the moment a caller names, and nothing when the caller
// names none.
//
// The rows of the tree hold their moments in the type of the driver, and a
// column that holds no moment is a column that holds nothing.
func momentAt(moment *time.Time) pgtype.Timestamptz {
	if moment == nil {
		return pgtype.Timestamptz{}
	}
	return sqlc.At(*moment)
}
