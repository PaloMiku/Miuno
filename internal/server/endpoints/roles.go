/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"net/http"

	"github.com/PaloMiku/miuno/internal/core/role"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the role endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchRoleShow  = "de5502bf-009a-4639-86c1-fec349e46dcb"
	errIDNoSuchRoleUsers = "30aaaee3-4792-48dc-ab0d-cf501a575ac5"
	errIDNoSuchRoleNotes = "eb70323a-df61-4dd4-ad90-89c83c7cf26e"
)

// rolesList returns the roles that everybody may see.
//
// The rules are the ones of the upstream roles/list endpoint.
func rolesList(ctx context.Context, req *api.Request) (any, error) {
	if _, err := currentUser(ctx, req); err != nil {
		return nil, err
	}

	service := req.Deps.Roles

	roles, err := service.List(ctx)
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

// rolesShow shows a role.
//
// The rules are the ones of the upstream roles/show endpoint: only a role that
// is public is answered.
func rolesShow(ctx context.Context, req *api.Request) (any, error) {
	if _, err := currentUser(ctx, req); err != nil {
		return nil, err
	}

	roleID, err := requiredIDParam(req.Params, "roleId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Roles

	target, err := service.FindPublic(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newRoleError("No such role.", "NO_SUCH_ROLE", errIDNoSuchRoleShow)
	}

	return service.Pack(ctx, target)
}

// rolesUsers returns the accounts that hold a role.
//
// The rules are the ones of the upstream roles/users endpoint: the role has to
// be public and explorable.
func rolesUsers(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	roleID, err := requiredIDParam(req.Params, "roleId")
	if err != nil {
		return nil, err
	}

	page, err := readRolePageParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Roles

	target, err := service.FindPublic(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if target == nil || !target.IsExplorable {
		return nil, newRoleError("No such role.", "NO_SUCH_ROLE", errIDNoSuchRoleUsers)
	}

	assignments, err := service.Users(ctx, target, role.UsersOptions{
		Limit:   page.limit,
		SinceID: page.sinceID,
		UntilID: page.untilID,
	})
	if err != nil {
		return nil, err
	}

	accounts := req.Deps.Users

	ids := make([]string, 0, len(assignments))
	for _, a := range assignments {
		ids = append(ids, a.UserID)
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
	for _, a := range assignments {
		account, ok := byID[a.UserID]
		if !ok {
			continue
		}
		out = append(out, map[string]any{
			"id":   a.ID,
			"user": account,
		})
	}
	return out, nil
}

// rolesNotes returns the notes of a role.
//
// The rules are the ones of the upstream roles/notes endpoint: the role has to
// be public, and the notes of a role that nobody may explore stay out of the
// list.
func rolesNotes(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	roleID, err := requiredIDParam(req.Params, "roleId")
	if err != nil {
		return nil, err
	}

	page, err := readRolePageParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Roles

	target, err := service.FindPublic(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newRoleError("No such role.", "NO_SUCH_ROLE", errIDNoSuchRoleNotes)
	}
	if !target.IsExplorable {
		return []any{}, nil
	}

	notes, err := service.Notes(ctx, target, me, role.NotesOptions{
		Limit:   page.limit,
		SinceID: page.sinceID,
		UntilID: page.untilID,
	})
	if err != nil {
		return nil, err
	}

	return packNotes(ctx, req, notes, me)
}

// rolePageParams holds the pagination of the lists of the role domain.
type rolePageParams struct {
	// limit is the number of rows the list holds.
	limit int
	// sinceID is the identifier of the newest row of the list.
	sinceID *string
	// untilID is the identifier of the oldest row of the list.
	untilID *string
}

// readRolePageParams reads the pagination of a list of the role domain.
//
// The rules are the ones of the upstream param definitions.
func readRolePageParams(req *api.Request) (rolePageParams, error) {
	out := rolePageParams{limit: 10}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return out, err
	}
	out.sinceID = sinceID

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return out, err
	}
	out.untilID = untilID

	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return out, apierr.NewInvalidParam()
		}
		out.limit = int(limit)
	}

	return out, nil
}

// newRoleError renders an error of the role endpoints.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newRoleError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
