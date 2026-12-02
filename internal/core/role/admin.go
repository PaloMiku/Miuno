/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package role

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/core/policy"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The reasons an operation on a role can fail.
var (
	// ErrAlreadyAssigned is returned when the account already holds the role.
	ErrAlreadyAssigned = errors.New("role: the account already holds the role")
	// ErrNotAssigned is returned when the account does not hold the role.
	ErrNotAssigned = errors.New("role: the account does not hold the role")
)

// All returns every role of the instance.
//
// The rules are the ones of the upstream admin/roles/list endpoint: the roles
// are ordered by the moment they were used the last time, the newest one
// first. The roles that were used at the same moment are ordered by their
// identifier, so that the order of the list is always the same.
func (s *Service) All(ctx context.Context) ([]*sqlc.Role, error) {
	rows, err := s.queries.RoleAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("role: read the roles: %w", err)
	}

	out := make([]*sqlc.Role, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// Find returns the role with the given identifier.
//
// It returns nil when there is no such role. The rules are the ones of the
// upstream RoleService, which looks every role up, no matter whether everybody
// may see it.
func (s *Service) Find(ctx context.Context, id string) (*sqlc.Role, error) {
	r, err := s.queries.RoleOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("role: look up the role: %w", err)
	}
	return &r, nil
}

// CreateOptions describes a role to make.
type CreateOptions struct {
	// Name is the display name of the role.
	Name string
	// Description describes the role.
	Description string
	// Color is the colour of the badge of the role.
	Color *string
	// IconURL is the icon of the badge of the role.
	IconURL *string
	// Target is `manual` for a role that is assigned by hand and
	// `conditional` for a role that is assigned by a condition.
	Target string
	// CondFormula holds the condition of a conditional role.
	CondFormula map[string]any
	// IsPublic reports whether every user may see the role.
	IsPublic bool
	// IsModerator reports whether the role grants the moderator privilege.
	IsModerator bool
	// IsAdministrator reports whether the role grants the administrator
	// privilege.
	IsAdministrator bool
	// IsExplorable reports whether the accounts of the role may be looked up.
	IsExplorable bool
	// AsBadge reports whether the role is shown as a badge.
	AsBadge bool
	// PreserveAssignmentOnMoveAccount reports whether the accounts of the
	// role keep the role when they move.
	PreserveAssignmentOnMoveAccount bool
	// CanEditMembersByModerator reports whether a moderator may change the
	// accounts of the role.
	CanEditMembersByModerator bool
	// DisplayOrder orders the roles.
	DisplayOrder int
	// Policies holds the policies the role overrides.
	Policies map[string]any
}

// Create makes a role.
//
// The rules are the ones of the upstream RoleService.create.
func (s *Service) Create(ctx context.Context, opts CreateOptions) (*sqlc.Role, error) {
	now := sqlc.Now()
	id := mid.AID(now.Time)

	condFormula, err := json.Marshal(documentOrEmpty(opts.CondFormula))
	if err != nil {
		return nil, fmt.Errorf("role: read the condition of the role: %w", err)
	}

	policies, err := json.Marshal(policy.Filter(opts.Policies))
	if err != nil {
		return nil, fmt.Errorf("role: read the policies of the role: %w", err)
	}

	if err := s.queries.RoleCreate(ctx, sqlc.RoleCreateParams{
		ID:                              id,
		UpdatedAt:                       now,
		Name:                            opts.Name,
		Description:                     opts.Description,
		IsPublic:                        opts.IsPublic,
		IsModerator:                     opts.IsModerator,
		IsAdministrator:                 opts.IsAdministrator,
		Policies:                        policies,
		Color:                           opts.Color,
		CanEditMembersByModerator:       opts.CanEditMembersByModerator,
		LastUsedAt:                      now,
		Target:                          sqlc.RoleTargetEnum(opts.Target),
		CondFormula:                     condFormula,
		IconURL:                         opts.IconURL,
		AsBadge:                         opts.AsBadge,
		DisplayOrder:                    int32(opts.DisplayOrder),
		IsExplorable:                    opts.IsExplorable,
		PreserveAssignmentOnMoveAccount: opts.PreserveAssignmentOnMoveAccount,
	}); err != nil {
		return nil, fmt.Errorf("role: insert the role: %w", err)
	}

	// A role that was made may be held by an account whose condition it
	// meets before anyone assigned it.
	user.ForgetRoles()

	return s.Find(ctx, id)
}

// Update changes a role.
//
// The rules are the ones of the upstream RoleService.update: only the
// properties that the caller names change, and the moment of the change is
// always written.
func (s *Service) Update(ctx context.Context, id string, sets map[string]any) (*sqlc.Role, error) {
	params := sqlc.RoleUpdateParams{UpdatedAt: sqlc.Now(), ID: id}

	if value, ok := sets["name"]; ok {
		params.GivenName = true
		name := value.(string)
		params.Name = &name
	}
	if value, ok := sets["description"]; ok {
		params.GivenDescription = true
		description := value.(string)
		params.Description = &description
	}
	if value, ok := sets["isPublic"]; ok {
		params.GivenIsPublic = true
		isPublic := value.(bool)
		params.IsPublic = &isPublic
	}
	if value, ok := sets["isModerator"]; ok {
		params.GivenIsModerator = true
		isModerator := value.(bool)
		params.IsModerator = &isModerator
	}
	if value, ok := sets["isAdministrator"]; ok {
		params.GivenIsAdministrator = true
		isAdministrator := value.(bool)
		params.IsAdministrator = &isAdministrator
	}
	if value, ok := sets["policies"]; ok {
		document, ok := documentOrEmpty(value).(map[string]any)
		if !ok {
			document = map[string]any{}
		}
		raw, err := json.Marshal(policy.Filter(document))
		if err != nil {
			return nil, fmt.Errorf("role: read the policies of the role: %w", err)
		}
		params.GivenPolicies = true
		params.Policies = raw
	}
	if value, ok := sets["color"]; ok {
		params.GivenColor = true
		if value != nil {
			color := value.(string)
			params.Color = &color
		}
	}
	if value, ok := sets["canEditMembersByModerator"]; ok {
		params.GivenCanEditMembersByModerator = true
		canEdit := value.(bool)
		params.CanEditMembersByModerator = &canEdit
	}
	if value, ok := sets["target"]; ok {
		params.GivenTarget = true
		target := sqlc.RoleTargetEnum(value.(string))
		params.Target = &target
	}
	if value, ok := sets["condFormula"]; ok {
		raw, err := json.Marshal(documentOrEmpty(value))
		if err != nil {
			return nil, fmt.Errorf("role: read the condition of the role: %w", err)
		}
		params.GivenCondFormula = true
		params.CondFormula = raw
	}
	if value, ok := sets["iconUrl"]; ok {
		params.GivenIconURL = true
		if value != nil {
			iconURL := value.(string)
			params.IconURL = &iconURL
		}
	}
	if value, ok := sets["asBadge"]; ok {
		params.GivenAsBadge = true
		asBadge := value.(bool)
		params.AsBadge = &asBadge
	}
	if value, ok := sets["displayOrder"]; ok {
		params.GivenDisplayOrder = true
		displayOrder := int32(value.(int))
		params.DisplayOrder = &displayOrder
	}
	if value, ok := sets["isExplorable"]; ok {
		params.GivenIsExplorable = true
		isExplorable := value.(bool)
		params.IsExplorable = &isExplorable
	}
	if value, ok := sets["preserveAssignmentOnMoveAccount"]; ok {
		params.GivenPreserveAssignmentOnMoveAccount = true
		preserve := value.(bool)
		params.PreserveAssignmentOnMoveAccount = &preserve
	}

	if err := s.queries.RoleUpdate(ctx, params); err != nil {
		return nil, fmt.Errorf("role: update the role: %w", err)
	}

	// The change reaches every account that holds the role and every
	// account whose condition it meets now or met before, so the roles the
	// process holds answer for a role that is gone.
	user.ForgetRoles()

	return s.Find(ctx, id)
}

// Delete takes a role away.
func (s *Service) Delete(ctx context.Context, id string) error {
	if err := s.queries.RoleDelete(ctx, id); err != nil {
		return fmt.Errorf("role: delete the role: %w", err)
	}

	user.ForgetRoles()
	return nil
}

// Assign gives a role to an account.
//
// The rules are the ones of the upstream RoleService.assign: an assignment
// that ended is taken away and made again, and an assignment that still holds
// is refused.
func (s *Service) Assign(ctx context.Context, userID, roleID string, expiresAt *time.Time) error {
	now := sqlc.Now()

	existing, err := s.assignment(ctx, roleID, userID)
	if err != nil {
		return err
	}
	if existing != nil {
		if existing.ExpiresAt != nil && existing.ExpiresAt.Before(now.Time) {
			if err := s.deleteAssignment(ctx, existing.ID); err != nil {
				return err
			}
		} else {
			return ErrAlreadyAssigned
		}
	}

	if err := s.queries.RoleAssignmentCreate(ctx, sqlc.RoleAssignmentCreateParams{
		ID:        mid.AID(now.Time),
		ExpiresAt: momentAt(expiresAt),
		RoleID:    roleID,
		UserID:    userID,
	}); err != nil {
		return fmt.Errorf("role: insert the assignment: %w", err)
	}

	user.ForgetRoles()

	return s.touch(ctx, roleID, now)
}

// Unassign takes a role away from an account.
//
// The rules are the ones of the upstream RoleService.unassign: an assignment
// that ended is taken away, and the account does not hold the role then.
func (s *Service) Unassign(ctx context.Context, userID, roleID string) error {
	now := sqlc.Now()

	existing, err := s.assignment(ctx, roleID, userID)
	if err != nil {
		return err
	}
	if existing == nil {
		return ErrNotAssigned
	}
	if existing.ExpiresAt != nil && existing.ExpiresAt.Before(now.Time) {
		if err := s.deleteAssignment(ctx, existing.ID); err != nil {
			return err
		}
		return ErrNotAssigned
	}

	if err := s.deleteAssignment(ctx, existing.ID); err != nil {
		return err
	}

	return s.touch(ctx, roleID, now)
}

// AssignmentsOptions describes a list of the assignments of a role.
type AssignmentsOptions struct {
	// Limit is the number of assignments the list holds.
	Limit int
	// SinceID is the identifier of the newest row of the list.
	SinceID *string
	// UntilID is the identifier of the oldest row of the list.
	UntilID *string
	// SinceDate is the moment the newest row of the list was made at.
	SinceDate *time.Time
	// UntilDate is the moment the oldest row of the list was made at.
	UntilDate *time.Time
}

// Assignments returns the assignments of a role.
//
// The rules are the ones of the upstream QueryService.makePaginationQuery: the
// list holds the newest assignment first, unless the caller names a starting
// point, and the assignments that ended stay out of it.
func (s *Service) Assignments(ctx context.Context, roleID string, opts AssignmentsOptions) ([]*Assignment, error) {
	var sinceID, untilID *string
	ascending := false

	switch {
	case opts.SinceID != nil && opts.UntilID != nil:
		sinceID, untilID = opts.SinceID, opts.UntilID
	case opts.SinceID != nil:
		sinceID = opts.SinceID
		ascending = true
	case opts.UntilID != nil:
		untilID = opts.UntilID
	case opts.SinceDate != nil && opts.UntilDate != nil:
		since, until := mid.AID(*opts.SinceDate), mid.AID(*opts.UntilDate)
		sinceID, untilID = &since, &until
	case opts.SinceDate != nil:
		since := mid.AID(*opts.SinceDate)
		sinceID = &since
		ascending = true
	case opts.UntilDate != nil:
		until := mid.AID(*opts.UntilDate)
		untilID = &until
	}

	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}

	var (
		rows []sqlc.RoleAssignment
		err  error
	)
	if ascending {
		rows, err = s.queries.RoleAssignmentsAsc(ctx, sqlc.RoleAssignmentsAscParams{
			RoleID:  roleID,
			Now:     sqlc.Now(),
			SinceID: sinceID,
			UntilID: untilID,
			Limit:   int32(limit),
		})
	} else {
		rows, err = s.queries.RoleAssignmentsDesc(ctx, sqlc.RoleAssignmentsDescParams{
			RoleID:  roleID,
			Now:     sqlc.Now(),
			SinceID: sinceID,
			UntilID: untilID,
			Limit:   int32(limit),
		})
	}
	if err != nil {
		return nil, fmt.Errorf("role: read the assignments of the role: %w", err)
	}

	out := make([]*Assignment, 0, len(rows))
	for _, row := range rows {
		out = append(out, assignmentOf(row))
	}
	return out, nil
}

// assignment returns the assignment of an account to a role.
//
// It returns nil when the account does not hold the role.
func (s *Service) assignment(ctx context.Context, roleID, userID string) (*Assignment, error) {
	row, err := s.queries.RoleAssignmentOf(ctx, sqlc.RoleAssignmentOfParams{
		RoleID: roleID,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("role: look up the assignment: %w", err)
	}
	return assignmentOf(row), nil
}

// deleteAssignment takes an assignment away.
func (s *Service) deleteAssignment(ctx context.Context, id string) error {
	if err := s.queries.RoleAssignmentDelete(ctx, id); err != nil {
		return fmt.Errorf("role: delete the assignment: %w", err)
	}

	// Every call that ends an assignment comes through here, including the
	// one that makes room for a new assignment of the same role.
	user.ForgetRoles()
	return nil
}

// touch remembers the moment the role was used the last time.
//
// The upstream backend does the same, so that the roles of the administration
// are ordered by the moment they were used.
func (s *Service) touch(ctx context.Context, roleID string, now pgtype.Timestamptz) error {
	if err := s.queries.RoleTouch(ctx, sqlc.RoleTouchParams{
		LastUsedAt: now,
		ID:         roleID,
	}); err != nil {
		return fmt.Errorf("role: remember the moment of the use of the role: %w", err)
	}
	return nil
}

// documentOrEmpty returns the document of a value, or an empty one when the
// value is no document.
func documentOrEmpty(value any) any {
	if value == nil {
		return map[string]any{}
	}
	if document, ok := value.(map[string]any); ok {
		if document == nil {
			return map[string]any{}
		}
		return document
	}
	return value
}
