/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/policy"
	"github.com/PaloMiku/miuno/internal/core/role"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the roles of the
// administration.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDAdminNoSuchRoleShow       = "07dc7d34-c0d8-49b7-96c6-db3ce64ee0b3"
	errIDAdminNoSuchRoleUsers      = "224eff5e-2488-4b18-b3e7-f50d94421648"
	errIDAdminNoSuchRoleUpdate     = "cd23ef55-09ad-428a-ac61-95a45e124b32"
	errIDAdminNoSuchRoleDelete     = "de0d6ecd-8e0a-4253-88ff-74bc89ae3d45"
	errIDAdminNoSuchRoleAssign     = "6503c040-6af4-4ed9-bf07-f2dd16678eab"
	errIDAdminNoSuchRoleUnassign   = "6e519036-a70d-4c76-b679-bc8fb18194e2"
	errIDAdminNoSuchUserAssign     = "558ea170-f653-4700-94d0-5a818371d0df"
	errIDAdminNoSuchUserUnassign   = "2b730f78-1179-461b-88ad-d24c9af1a5ce"
	errIDAdminAccessDeniedAssign   = "25b5bc31-dc79-4ebd-9bd2-c84978fd052c"
	errIDAdminAccessDeniedUn       = "24636eee-e8c1-493e-94b2-e16ad401e262"
	errIDAdminPrivilegedRoleCreate = "123a11ee-0695-4891-b8c5-d39f67872581"
	errIDAdminPrivilegedRoleUpdate = "10e5e267-c86d-4441-aa46-2c5105d740e1"
)

// adminRolesList returns every role of the instance.
//
// The rules are the ones of the upstream admin/roles/list endpoint: the roles
// are ordered by the moment they were used the last time.
func adminRolesList(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	service := req.Deps.Roles

	roles, err := service.All(ctx)
	if err != nil {
		return nil, err
	}

	out := []any{}
	for _, r := range roles {
		packed, err := service.Pack(ctx, r)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// adminRolesShow shows a role.
//
// The rules are the ones of the upstream admin/roles/show endpoint: every
// moderator may see every role, no matter whether everybody may see it.
func adminRolesShow(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	roleID, err := requiredIDParam(req.Params, "roleId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Roles

	target, err := service.Find(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newAdminError("No such role.", "NO_SUCH_ROLE", errIDAdminNoSuchRoleShow)
	}

	return service.Pack(ctx, target)
}

// adminRolesUsers returns the accounts that hold a role.
//
// The rules are the ones of the upstream admin/roles/users endpoint: the
// assignments that ended stay out of the list.
func adminRolesUsers(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	roleID, err := requiredIDParam(req.Params, "roleId")
	if err != nil {
		return nil, err
	}

	page, err := readAdminRolePageParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Roles

	target, err := service.Find(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newAdminError("No such role.", "NO_SUCH_ROLE", errIDAdminNoSuchRoleUsers)
	}

	assignments, err := service.Assignments(ctx, roleID, role.AssignmentsOptions{
		Limit:     page.limit,
		SinceID:   page.sinceID,
		UntilID:   page.untilID,
		SinceDate: page.sinceDate,
		UntilDate: page.untilDate,
	})
	if err != nil {
		return nil, err
	}

	accounts := req.Deps.Users

	ids := make([]string, 0, len(assignments))
	for _, assignment := range assignments {
		ids = append(ids, assignment.UserID)
	}

	found, err := accounts.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	packed, err := accounts.PackMany(ctx, found, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}

	byID := make(map[string]map[string]any, len(found))
	for i := range found {
		byID[found[i].ID] = packed[i]
	}

	out := []any{}
	for _, assignment := range assignments {
		account, ok := byID[assignment.UserID]
		if !ok {
			continue
		}

		created, err := mid.ParseAID(assignment.ID)
		if err != nil {
			return nil, fmt.Errorf("endpoints: read the creation time of the assignment: %w", err)
		}

		item := map[string]any{
			"id":        assignment.ID,
			"createdAt": isoTime(created),
			"user":      account,
			"expiresAt": nil,
		}
		if assignment.ExpiresAt != nil {
			item["expiresAt"] = isoTime(*assignment.ExpiresAt)
		}

		out = append(out, item)
	}
	return out, nil
}

// adminRolesCreate makes a role.
//
// The rules are the ones of the upstream admin/roles/create endpoint.
func adminRolesCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireAdministrator(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := readRoleCreateParams(req)
	if err != nil {
		return nil, err
	}
	if opts.Target != "manual" && (opts.IsAdministrator || opts.IsModerator) {
		return nil, newAdminError("Administrator or moderator role must be a manual role.", "PRIVILEGED_ROLE_MUST_BE_MANUAL", errIDAdminPrivilegedRoleCreate)
	}

	service := req.Deps.Roles

	created, err := service.Create(ctx, opts)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "createRole", map[string]any{
		"roleId": created.ID,
		"role":   created,
	}); err != nil {
		return nil, err
	}

	return service.Pack(ctx, created)
}

// adminRolesUpdate changes a role.
//
// The rules are the ones of the upstream admin/roles/update endpoint: only the
// properties that the caller names change.
func adminRolesUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireAdministrator(ctx, req)
	if err != nil {
		return nil, err
	}

	roleID, err := requiredIDParam(req.Params, "roleId")
	if err != nil {
		return nil, err
	}

	sets, err := readRoleUpdateParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Roles

	before, err := service.Find(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, newAdminError("No such role.", "NO_SUCH_ROLE", errIDAdminNoSuchRoleUpdate)
	}

	target := before.Target
	if value, ok := sets["target"]; ok {
		target = sqlc.RoleTargetEnum(value.(string))
	}
	if target != sqlc.RoleTargetEnumManual {
		if value, ok := sets["isModerator"]; ok && value.(bool) {
			return nil, newAdminError("Administrator or moderator role must be a manual role.", "PRIVILEGED_ROLE_MUST_BE_MANUAL", errIDAdminPrivilegedRoleUpdate)
		}
		if value, ok := sets["isAdministrator"]; ok && value.(bool) {
			return nil, newAdminError("Administrator or moderator role must be a manual role.", "PRIVILEGED_ROLE_MUST_BE_MANUAL", errIDAdminPrivilegedRoleUpdate)
		}
		// Moving a role to a condition or leaving it there ends its
		// privileges, even when the caller did not name the flags.
		sets["isModerator"] = false
		sets["isAdministrator"] = false
	}

	after, err := service.Update(ctx, roleID, sets)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "updateRole", map[string]any{
		"roleId": roleID,
		"before": before,
		"after":  after,
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminRolesDelete takes a role away.
//
// The rules are the ones of the upstream admin/roles/delete endpoint: the
// accounts of the role lose the role as well.
func adminRolesDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireAdministrator(ctx, req)
	if err != nil {
		return nil, err
	}

	roleID, err := requiredIDParam(req.Params, "roleId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Roles

	before, err := service.Find(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, newAdminError("No such role.", "NO_SUCH_ROLE", errIDAdminNoSuchRoleDelete)
	}

	if err := service.Delete(ctx, roleID); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "deleteRole", map[string]any{
		"roleId": roleID,
		"role":   before,
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminRolesAssign gives a role to an account.
//
// The rules are the ones of the upstream admin/roles/assign endpoint: only an
// administrator may change the accounts of a role that the moderators may not
// change.
func adminRolesAssign(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	roleID, err := requiredIDParam(req.Params, "roleId")
	if err != nil {
		return nil, err
	}

	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	expiresAt, err := expiresAtParam(req.Params)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Roles

	target, err := service.Find(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newAdminError("No such role.", "NO_SUCH_ROLE", errIDAdminNoSuchRoleAssign)
	}

	if err := requireRoleEditor(ctx, req, me, target, errIDAdminAccessDeniedAssign); err != nil {
		return nil, err
	}

	accounts := req.Deps.Users

	account, err := accounts.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if account == nil {
		return nil, newAdminError("No such user.", "NO_SUCH_USER", errIDAdminNoSuchUserAssign)
	}

	// The upstream implementation ignores a request that ends before it
	// begins.
	if expiresAt != nil && !expiresAt.After(time.Now()) {
		return nil, nil
	}

	if err := service.Assign(ctx, userID, roleID, expiresAt); err != nil {
		if errors.Is(err, role.ErrAlreadyAssigned) {
			// The upstream implementation throws an error that its web
			// framework answers with an internal error.
			return nil, apierr.NewInternalError()
		}
		return nil, err
	}

	// The upstream implementation tells the account that it holds the role
	// now, when everybody may see the role.
	if target.IsPublic {
		if err := req.Deps.Notifications.Create(ctx, userID, sqlc.Notification{
			Type:   "roleAssigned",
			RoleID: roleID,
		}); err != nil {
			return nil, err
		}
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "assignRole", map[string]any{
		"roleId":       roleID,
		"roleName":     target.Name,
		"userId":       userID,
		"userUsername": account.Username,
		"expiresAt":    expiresAt,
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminRolesUnassign takes a role away from an account.
//
// The rules are the ones of the upstream admin/roles/unassign endpoint: only an
// administrator may change the accounts of a role that the moderators may not
// change.
func adminRolesUnassign(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	roleID, err := requiredIDParam(req.Params, "roleId")
	if err != nil {
		return nil, err
	}

	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Roles

	target, err := service.Find(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newAdminError("No such role.", "NO_SUCH_ROLE", errIDAdminNoSuchRoleUnassign)
	}

	if err := requireRoleEditor(ctx, req, me, target, errIDAdminAccessDeniedUn); err != nil {
		return nil, err
	}

	accounts := req.Deps.Users

	account, err := accounts.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if account == nil {
		return nil, newAdminError("No such user.", "NO_SUCH_USER", errIDAdminNoSuchUserUnassign)
	}

	if err := service.Unassign(ctx, userID, roleID); err != nil {
		if errors.Is(err, role.ErrNotAssigned) {
			// The upstream implementation throws an error that its web
			// framework answers with an internal error.
			return nil, apierr.NewInternalError()
		}
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "unassignRole", map[string]any{
		"roleId":       roleID,
		"roleName":     target.Name,
		"userId":       userID,
		"userUsername": account.Username,
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminRolesUpdateDefaultPolicies changes the policies of the instance.
//
// The rules are the ones of the upstream admin/roles/update-default-policies
// endpoint.
func adminRolesUpdateDefaultPolicies(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireAdministrator(ctx, req)
	if err != nil {
		return nil, err
	}

	policies, ok := req.Params["policies"].(map[string]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	before, err := meta.Load(ctx, req.Deps.Pool)
	if err != nil {
		return nil, err
	}

	policies = policy.Filter(policies)

	raw, err := json.Marshal(policies)
	if err != nil {
		return nil, fmt.Errorf("endpoints: read the policies: %w", err)
	}

	if err := req.Deps.Queries.MetaPoliciesSet(ctx, raw); err != nil {
		return nil, fmt.Errorf("endpoints: write the policies: %w", err)
	}
	meta.Forget()

	after, err := meta.Load(ctx, req.Deps.Pool)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "updateServerSettings", map[string]any{
		"before": before.Policies,
		"after":  after.Policies,
	}); err != nil {
		return nil, err
	}

	return nil, nil
}
