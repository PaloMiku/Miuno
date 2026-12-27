/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// Role is a row of the role table.
//
// The rows live in the package of the compiler of the queries, because the
// role domain reads them as well.
type Role = sqlc.Role

// IsModeratorRole reports whether a role grants the moderator privilege.
//
// Only a manual role grants a privilege: a conditional role is handed out
// and taken back by its condition, so its privilege would change without an
// event that an account could observe. A conditional role that still holds
// the flag in the database is ignored here as well as cleared by the
// migration of the release.
func IsModeratorRole(role Role, includeAdmins bool) bool {
	return role.Target == sqlc.RoleTargetEnumManual && (role.IsModerator || (includeAdmins && role.IsAdministrator))
}

// IsAdministratorRole reports whether a role grants the administrator
// privilege. Only a manual role grants a privilege.
func IsAdministratorRole(role Role) bool {
	return role.Target == sqlc.RoleTargetEnumManual && role.IsAdministrator
}

// Roles returns the roles of a user.
//
// Beside the roles that are assigned by hand, the conditional roles whose
// condition holds for the user are returned as well.
//
// The answer is kept for a moment, because a call of the API asks for it two
// or three times and the answer is a property of the account rather than of
// the call. See roleCacheTTL.
func (s *Service) Roles(ctx context.Context, userID string) ([]Role, error) {
	if roles, ok := cachedRoles(s.pool, userID); ok {
		return roles, nil
	}

	roles, err := s.readRoles(ctx, userID)
	if err != nil {
		return nil, err
	}

	return cacheRoles(s.pool, userID, roles), nil
}

// readRoles reads the roles of a user from the tables.
func (s *Service) readRoles(ctx context.Context, userID string) ([]Role, error) {
	assigned, err := s.assignedRoles(ctx, userID)
	if err != nil {
		return nil, err
	}

	conditional, err := s.conditionalRoles(ctx)
	if err != nil {
		return nil, err
	}
	if len(conditional) == 0 {
		return assigned, nil
	}

	user, err := s.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return assigned, nil
	}

	out := append([]Role(nil), assigned...)
	for _, role := range conditional {
		formula, err := sqlc.JSONObject(role.CondFormula)
		if err != nil {
			return nil, fmt.Errorf("user: read the condition of the role: %w", err)
		}
		if evalCond(user, assigned, formula) {
			out = append(out, role)
		}
	}
	return out, nil
}

// AllRoles returns every role of the instance.
//
// The upstream implementation reads them with the getRoles method of the
// RoleService, which the account update needs to know which decorations of
// the avatar are free to use.
func (s *Service) AllRoles(ctx context.Context) ([]Role, error) {
	roles, err := s.queries.RoleAllOrdered(ctx)
	if err != nil {
		return nil, fmt.Errorf("user: read the roles: %w", err)
	}

	out := make([]Role, 0, len(roles))
	out = append(out, roles...)
	return out, nil
}

// assignedRoles returns the roles of a user that are assigned by hand.
func (s *Service) assignedRoles(ctx context.Context, userID string) ([]Role, error) {
	rows, err := s.queries.RoleAssignedOf(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("user: read the roles: %w", err)
	}

	out := make([]Role, 0, len(rows))
	out = append(out, rows...)
	return out, nil
}

// conditionalRoles returns the roles that are assigned by a condition.
func (s *Service) conditionalRoles(ctx context.Context) ([]Role, error) {
	rows, err := s.queries.RoleConditional(ctx)
	if err != nil {
		return nil, fmt.Errorf("user: read the conditional roles: %w", err)
	}

	out := make([]Role, 0, len(rows))
	out = append(out, rows...)
	return out, nil
}

// IsModerator reports whether the user holds the moderator privilege.
//
// The upstream implementation grants the privilege to the root user of the
// instance and to every user with a moderator or administrator role.
func (s *Service) IsModerator(ctx context.Context, userID string) (bool, error) {
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return false, err
	}
	if instance.RootUserID != nil && *instance.RootUserID == userID {
		return true, nil
	}

	roles, err := s.Roles(ctx, userID)
	if err != nil {
		return false, err
	}
	for _, role := range roles {
		if IsModeratorRole(role, true) {
			return true, nil
		}
	}
	return false, nil
}

// IsAdministrator reports whether the user holds the administrator privilege.
func (s *Service) IsAdministrator(ctx context.Context, userID string) (bool, error) {
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return false, err
	}
	if instance.RootUserID != nil && *instance.RootUserID == userID {
		return true, nil
	}

	roles, err := s.Roles(ctx, userID)
	if err != nil {
		return false, err
	}
	for _, role := range roles {
		if IsAdministratorRole(role) {
			return true, nil
		}
	}
	return false, nil
}

// Policies returns the policies of a user.
func (s *Service) Policies(ctx context.Context, userID string) (map[string]any, error) {
	return s.PoliciesOf(ctx, &userID)
}

// PoliciesOf returns the policies of a user.
//
// A user that is not there holds the policies of the instance, the way the
// upstream backend resolves the policies of a visitor.
func (s *Service) PoliciesOf(ctx context.Context, userID *string) (map[string]any, error) {
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}

	if userID == nil {
		resolver := NewPolicies(instance.Policies, s.cfg.MaxFileSize)
		return resolver.Resolve(nil), nil
	}

	roles, err := s.Roles(ctx, *userID)
	if err != nil {
		return nil, err
	}

	return policiesWith(instance, roles, s.cfg.MaxFileSize)
}

// PoliciesInTransaction resolves the user's roles with the same queries as the write.
func (s *Service) PoliciesInTransaction(ctx context.Context, q *sqlc.Queries, userID string, instancePolicies json.RawMessage) (map[string]any, error) {
	reader := *s
	reader.queries = q
	roles, err := reader.Roles(ctx, userID)
	if err != nil {
		return nil, err
	}
	return policiesWith(&meta.Meta{Policies: instancePolicies}, roles, s.cfg.MaxFileSize)
}

// policiesWith answers with the policies of an account over the roles of it.
//
// It is shared by the packing of one account and the packing of a batch, which
// reads the roles of the batch once.
func policiesWith(instance *meta.Meta, roles []Role, maxFileSize int64) (map[string]any, error) {
	resolver := NewPolicies(instance.Policies, maxFileSize)

	rolePolicies := make([]map[string]any, 0, len(roles))
	for _, role := range roles {
		policies, err := sqlc.JSONObject(role.Policies)
		if err != nil {
			return nil, fmt.Errorf("user: read the policies of the role: %w", err)
		}
		rolePolicies = append(rolePolicies, policies)
	}

	return resolver.Resolve(rolePolicies), nil
}

// evalCond evaluates the condition of a conditional role.
//
// The conditions mirror the ones of the upstream RoleService.
func evalCond(user *sqlc.User, roles []Role, formula map[string]any) bool {
	if formula == nil {
		return false
	}

	kind, _ := formula["type"].(string)
	switch kind {
	case "and":
		for _, value := range condValues(formula) {
			if !evalCond(user, roles, condObject(value)) {
				return false
			}
		}
		return true
	case "or":
		for _, value := range condValues(formula) {
			if evalCond(user, roles, condObject(value)) {
				return true
			}
		}
		return false
	case "not":
		return !evalCond(user, roles, condObject(formula["value"]))
	case "roleAssignedTo":
		roleID, _ := formula["roleId"].(string)
		for _, role := range roles {
			if role.ID == roleID {
				return true
			}
		}
		return false
	case "isLocal":
		return true
	case "isRemote":
		return false
	case "isSuspended":
		return user.IsSuspended
	case "isLocked":
		return user.IsLocked
	case "isBot":
		return user.IsBot
	case "isCat":
		return user.IsCat
	case "isExplorable":
		return user.IsExplorable
	case "createdLessThan":
		created, ok := condTime(user, formula)
		if !ok {
			return false
		}
		seconds, ok := condNumber(formula, "sec")
		if !ok {
			return false
		}
		return created.After(time.Now().Add(-time.Duration(seconds) * time.Second))
	case "createdMoreThan":
		created, ok := condTime(user, formula)
		if !ok {
			return false
		}
		seconds, ok := condNumber(formula, "sec")
		if !ok {
			return false
		}
		return created.Before(time.Now().Add(-time.Duration(seconds) * time.Second))
	case "followersLessThanOrEq":
		value, ok := condNumber(formula, "value")
		return ok && float64(user.FollowersCount) <= value
	case "followersMoreThanOrEq":
		value, ok := condNumber(formula, "value")
		return ok && float64(user.FollowersCount) >= value
	case "followingLessThanOrEq":
		value, ok := condNumber(formula, "value")
		return ok && float64(user.FollowingCount) <= value
	case "followingMoreThanOrEq":
		value, ok := condNumber(formula, "value")
		return ok && float64(user.FollowingCount) >= value
	case "notesLessThanOrEq":
		value, ok := condNumber(formula, "value")
		return ok && float64(user.NotesCount) <= value
	case "notesMoreThanOrEq":
		value, ok := condNumber(formula, "value")
		return ok && float64(user.NotesCount) >= value
	default:
		return false
	}
}

// condValues returns the values of a condition.
func condValues(formula map[string]any) []any {
	values, _ := formula["values"].([]any)
	return values
}

// condObject reads a nested condition.
func condObject(value any) map[string]any {
	obj, _ := value.(map[string]any)
	return obj
}

// condNumber reads a number of a condition.
func condNumber(formula map[string]any, name string) (float64, bool) {
	switch value := formula[name].(type) {
	case float64:
		return value, true
	case int:
		return float64(value), true
	case int64:
		return float64(value), true
	case json.Number:
		f, err := value.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

// condTime returns the creation time of a user.
func condTime(user *sqlc.User, _ map[string]any) (time.Time, bool) {
	created, err := mid.ParseAID(user.ID)
	if err != nil {
		return time.Time{}, false
	}
	return created, true
}
