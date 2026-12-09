/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// AdminListOptions describes a list of the accounts of the instance for the
// administration.
type AdminListOptions struct {
	// Limit is the number of accounts the list holds.
	Limit int
	// Offset is the number of accounts the list leaves out.
	Offset int
	// Sort orders the list.
	Sort string
	// State keeps only the accounts of that state.
	State string
	// Username keeps only the accounts whose name begins with it.
	Username *string
	// Origin keeps only the accounts of this instance, or only the accounts
	// of the other instances. An empty value keeps them all.
	Origin string
	// Hostname keeps only the accounts of that instance.
	Hostname *string
}

// AdminList returns the accounts of the instance for the administration.
//
// The rules are the ones of the upstream admin/show-users endpoint: the list
// holds the accounts of the state that the caller names, and the order of it
// is the one that the caller names.
func (s *Service) AdminList(ctx context.Context, opts AdminListOptions) ([]*sqlc.User, error) {
	state := opts.State
	if state == "" {
		state = "all"
	}

	var stateIDs []string
	switch state {
	case "admin", "moderator", "adminOrModerator":
		ids, err := s.privilegedIDs(ctx, state)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			return nil, nil
		}
		stateIDs = ids
	}

	params := sqlc.UserAdminListParams{
		State:      state,
		StateIDs:   stateIDs,
		AliveSince: sqlc.At(time.Now().Add(-5 * 24 * time.Hour)),
		Sort:       opts.Sort,
		Offset:     int32(opts.Offset),
	}

	// The upstream backend keeps the accounts of the other instances apart
	// from the accounts of this one.
	if opts.Origin == "local" || opts.Origin == "remote" {
		origin := opts.Origin
		params.Origin = &origin
	}

	if opts.Username != nil && *opts.Username != "" {
		pattern := strings.ToLower(*opts.Username) + "%"
		params.UsernamePattern = &pattern
	}

	// The upstream backend keeps the accounts of the instance of the host that
	// the caller names. A host that the caller left empty names no instance,
	// and the form of the list sends the empty text rather than leaving the
	// field out, so an empty name filters nothing.
	if opts.Hostname != nil && *opts.Hostname != "" {
		host := strings.ToLower(*opts.Hostname)
		params.Host = &host
	}

	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}
	params.Limit = int32(limit)

	accounts, err := s.queries.UserAdminList(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("user: read the accounts: %w", err)
	}

	out := make([]*sqlc.User, 0, len(accounts))
	for i := range accounts {
		out = append(out, &accounts[i])
	}

	return out, nil
}

// privilegedIDs returns the identifiers of the accounts that hold the
// administrator or the moderator privilege.
//
// The rules are the ones of the lookups of the privilege of an account
// (IsAdministrator, IsModerator): every account holds the privilege through a
// role of it, and the root user of the instance holds both without a role of
// its own. The list of the accounts of a privilege answers the way the lookup
// of the privilege answers, so the root user is one of them.
//
// The root user is read from the settings of the instance and not from a role,
// because that is where the sign up of the first account writes it: the
// instance of a source that the port was migrated from may hold no role at
// all, and its administrator still holds the privilege.
func (s *Service) privilegedIDs(ctx context.Context, state string) ([]string, error) {
	out, err := s.queries.UserPrivilegedIDs(ctx, state)
	if err != nil {
		return nil, fmt.Errorf("user: read the accounts of the roles: %w", err)
	}

	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, fmt.Errorf("user: read the root user of the instance: %w", err)
	}
	if instance.RootUserID != nil && !slices.Contains(out, *instance.RootUserID) {
		out = append(out, *instance.RootUserID)
	}

	return out, nil
}

// FindByEmail returns the account with the given mail address.
//
// The rules are the ones of the upstream admin/accounts/find-by-email
// endpoint: the mail address belongs to the profile of an account.
func (s *Service) FindByEmail(ctx context.Context, email string) (*sqlc.User, error) {
	account, err := s.queries.UserOfEmail(ctx, &email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("user: look up the account of the mail address: %w", err)
	}
	return &account, nil
}

// Suspend suspends an account.
//
// The rules are the ones of the upstream UserSuspendService.suspend: the
// account is marked as suspended, the requests of the account to follow
// another one and the requests of the other accounts to follow it are taken
// away, and the account follows nobody anymore.
//
// The upstream backend tells the other instances about the suspension, which
// the port has no way to do, because it has no other instance.
func (s *Service) Suspend(ctx context.Context, account *sqlc.User) error {
	if err := s.queries.UserSuspend(ctx, account.ID); err != nil {
		return fmt.Errorf("user: suspend the account: %w", err)
	}

	if err := s.queries.UserFollowRequestsDeleteOfUser(ctx, account.ID); err != nil {
		return fmt.Errorf("user: take the requests of the account away: %w", err)
	}

	if err := s.queries.UserFollowingsDeleteOfFollower(ctx, account.ID); err != nil {
		return fmt.Errorf("user: take the follows of the account away: %w", err)
	}

	return nil
}

// Unsuspend takes the suspension of an account away.
//
// The rules are the ones of the upstream UserSuspendService.unsuspend.
func (s *Service) Unsuspend(ctx context.Context, account *sqlc.User) error {
	if err := s.queries.UserUnsuspend(ctx, account.ID); err != nil {
		return fmt.Errorf("user: take the suspension of the account away: %w", err)
	}

	return nil
}

// SetModerationNote writes the note of the moderators about an account.
//
// The rules are the ones of the upstream admin/update-user-note endpoint.
func (s *Service) SetModerationNote(ctx context.Context, userID, text string) error {
	if err := s.queries.UserModerationNoteSet(ctx, sqlc.UserModerationNoteSetParams{
		Note:   text,
		UserID: userID,
	}); err != nil {
		return fmt.Errorf("user: write the note of the moderators: %w", err)
	}
	return nil
}

// Assignment is the assignment of an account to a role.
type Assignment struct {
	// ID is the identifier of the assignment.
	ID string
	// RoleID is the identifier of the role.
	RoleID string
	// UserID is the identifier of the account.
	UserID string
	// ExpiresAt is the moment the assignment ends.
	ExpiresAt *time.Time
	// CreatedAt is the moment the assignment was made.
	CreatedAt time.Time
}

// AssignmentsOf returns the assignments of an account to the roles.
//
// The rules are the ones of the upstream RoleService.getUserAssigns: the
// assignments that ended stay out of the list.
func (s *Service) AssignmentsOf(ctx context.Context, userID string) ([]Assignment, error) {
	rows, err := s.queries.UserActiveAssignments(ctx, sqlc.UserActiveAssignmentsParams{
		UserID: userID,
		Now:    sqlc.Now(),
	})
	if err != nil {
		return nil, fmt.Errorf("user: read the assignments of the account: %w", err)
	}

	out := make([]Assignment, 0, len(rows))
	for _, row := range rows {
		a := Assignment{
			ID:     row.ID,
			RoleID: row.RoleID,
			UserID: row.UserID,
		}
		if row.ExpiresAt.Valid {
			moment := row.ExpiresAt.Time
			a.ExpiresAt = &moment
		}

		// The moment of the assignment is held by the identifier of it.
		moment, err := mid.ParseAID(a.ID)
		if err != nil {
			return nil, fmt.Errorf("user: read the moment of the assignment: %w", err)
		}
		a.CreatedAt = moment

		out = append(out, a)
	}

	return out, nil
}
