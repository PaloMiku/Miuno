/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"time"

	"github.com/PaloMiku/miuno/internal/core/role"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// requireRoleEditor refuses a moderator that may not change the accounts of a
// role.
//
// The rules are the ones of the upstream admin/roles/assign endpoint: only an
// administrator may change the accounts of a role that the moderators may not
// change.
func requireRoleEditor(ctx context.Context, req *api.Request, me *sqlc.User, target *sqlc.Role, id string) error {
	if target.CanEditMembersByModerator {
		return nil
	}

	administrator, err := req.Deps.Users.IsAdministrator(ctx, me.ID)
	if err != nil {
		return err
	}
	if administrator {
		return nil
	}

	return newAdminError("Only administrators can edit members of the role.", "ACCESS_DENIED", id)
}

// adminRolePageParams holds the pagination of the lists of the roles of the
// administration.
type adminRolePageParams struct {
	// limit is the number of rows the list holds.
	limit int
	// sinceID is the identifier of the newest row of the list.
	sinceID *string
	// untilID is the identifier of the oldest row of the list.
	untilID *string
	// sinceDate is the moment the newest row of the list was made at.
	sinceDate *time.Time
	// untilDate is the moment the oldest row of the list was made at.
	untilDate *time.Time
}

// readAdminRolePageParams reads the pagination of a list of the roles of the
// administration.
//
// The rules are the ones of the upstream param definition of the
// admin/roles/users endpoint.
func readAdminRolePageParams(req *api.Request) (adminRolePageParams, error) {
	out := adminRolePageParams{limit: 10}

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

	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return out, err
	}
	out.sinceDate = sinceDate

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return out, err
	}
	out.untilDate = untilDate

	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return out, apierr.NewInvalidParam()
		}
		out.limit = int(limit)
	}

	return out, nil
}

// readRoleCreateParams reads the parameters of a role to make.
//
// The rules are the ones of the upstream param definition of the
// admin/roles/create endpoint.
func readRoleCreateParams(req *api.Request) (role.CreateOptions, error) {
	var out role.CreateOptions

	name, err := requiredStringParam(req.Params, "name")
	if err != nil {
		return out, err
	}
	out.Name = name

	description, err := requiredStringParam(req.Params, "description")
	if err != nil {
		return out, err
	}
	out.Description = description

	color, err := nullableStringParam(req.Params, "color")
	if err != nil {
		return out, err
	}
	out.Color = color

	iconURL, err := nullableStringParam(req.Params, "iconUrl")
	if err != nil {
		return out, err
	}
	out.IconURL = iconURL

	target, err := requiredStringParam(req.Params, "target")
	if err != nil {
		return out, err
	}
	if target != "manual" && target != "conditional" {
		return out, apierr.NewInvalidParam()
	}
	out.Target = target

	condFormula, err := requiredObjectParam(req.Params, "condFormula")
	if err != nil {
		return out, err
	}
	out.CondFormula = condFormula

	for _, field := range []struct {
		name string
		to   *bool
	}{
		{"isPublic", &out.IsPublic},
		{"isModerator", &out.IsModerator},
		{"isAdministrator", &out.IsAdministrator},
		{"asBadge", &out.AsBadge},
		{"canEditMembersByModerator", &out.CanEditMembersByModerator},
	} {
		value, err := requiredBoolParam(req.Params, field.name)
		if err != nil {
			return out, err
		}
		*field.to = value
	}

	// The upstream backend lets the explorer of a role be left out, and it
	// is false then.
	if raw, present := req.Params["isExplorable"]; present {
		value, ok := raw.(bool)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		out.IsExplorable = value
	}

	// The upstream backend lets the keeping of the role on a move be left
	// out, and it is false then.
	if raw, present := req.Params["preserveAssignmentOnMoveAccount"]; present {
		value, ok := raw.(bool)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		out.PreserveAssignmentOnMoveAccount = value
	}

	displayOrder, err := requiredIntParam(req.Params, "displayOrder")
	if err != nil {
		return out, err
	}
	out.DisplayOrder = displayOrder

	policies, err := requiredObjectParam(req.Params, "policies")
	if err != nil {
		return out, err
	}
	out.Policies = policies

	return out, nil
}

// readRoleUpdateParams reads the parameters of a change of a role.
//
// The rules are the ones of the upstream param definition of the
// admin/roles/update endpoint: a parameter that was not sent leaves the value
// alone, a parameter that was sent as null clears the value, and a parameter
// that was sent with a value changes it.
func readRoleUpdateParams(req *api.Request) (map[string]any, error) {
	out := map[string]any{}

	for _, name := range []string{"name", "description"} {
		value, err := optionalTextParam(req.Params, name)
		if err != nil {
			return nil, err
		}
		if value.Set {
			out[name] = value.Value
		}
	}

	for _, name := range []string{"color", "iconUrl"} {
		value, err := optionalTextParam(req.Params, name)
		if err != nil {
			return nil, err
		}
		if !value.Set {
			continue
		}
		if value.Null {
			out[name] = nil
			continue
		}
		out[name] = value.Value
	}

	value, err := optionalTextParam(req.Params, "target")
	if err != nil {
		return nil, err
	}
	if value.Set {
		if value.Null || (value.Value != "manual" && value.Value != "conditional") {
			return nil, apierr.NewInvalidParam()
		}
		out["target"] = value.Value
	}

	for _, name := range []string{"condFormula", "policies"} {
		document, err := optionalDocumentParam(req.Params, name)
		if err != nil {
			return nil, err
		}
		if document.Set {
			out[name] = document.Value
		}
	}

	for _, name := range []string{
		"isPublic",
		"isModerator",
		"isAdministrator",
		"isExplorable",
		"asBadge",
		"preserveAssignmentOnMoveAccount",
		"canEditMembersByModerator",
	} {
		flag, err := optionalFlagParam(req.Params, name)
		if err != nil {
			return nil, err
		}
		if flag.Set {
			out[name] = flag.Value
		}
	}

	number, err := optionalNumberParam(req.Params, "displayOrder")
	if err != nil {
		return nil, err
	}
	if number.Set {
		out["displayOrder"] = number.Value
	}

	return out, nil
}

// expiresAtParam reads the moment an assignment of a role ends.
//
// The upstream endpoint takes the moment in milliseconds since the epoch, and
// it lets the parameter be null.
func expiresAtParam(params api.Params) (*time.Time, error) {
	raw, present := params["expiresAt"]
	if !present || raw == nil {
		return nil, nil
	}
	value, ok := raw.(float64)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	moment := time.UnixMilli(int64(value))
	return &moment, nil
}
