/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/avatardecoration"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// adminAvatarDecorationsCreate makes a decoration of the avatars.
//
// The rules are the ones of the upstream admin/avatar-decorations/create
// endpoint: the account needs the policy of the role that lets it manage the
// decorations of the avatars.
func adminAvatarDecorationsCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := readAvatarDecorationCreateParams(req)
	if err != nil {
		return nil, err
	}

	service := avatardecoration.New(req.Deps.Pool, req.Deps.Queries)

	created, err := service.Create(ctx, opts)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "createAvatarDecoration", map[string]any{
		"avatarDecorationId": created.ID,
		"avatarDecoration":   avatarDecorationEntity(created),
	}); err != nil {
		return nil, err
	}

	return avatarDecorationPacked(created)
}

// adminAvatarDecorationsList lists the decorations of the avatars.
//
// The rules are the ones of the upstream admin/avatar-decorations/list
// endpoint: the list holds every decoration of the instance, and the
// pagination that the caller names is not used.
func adminAvatarDecorationsList(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireUser(ctx, req); err != nil {
		return nil, err
	}

	service := avatardecoration.New(req.Deps.Pool, req.Deps.Queries)

	decorations, err := service.All(ctx)
	if err != nil {
		return nil, err
	}

	out := []any{}
	for i := range decorations {
		packed, err := avatarDecorationPacked(&decorations[i])
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// adminAvatarDecorationsUpdate changes a decoration of the avatars.
//
// The rules are the ones of the upstream admin/avatar-decorations/update
// endpoint: only the properties that the caller names change.
func adminAvatarDecorationsUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	decorationID, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}

	sets, err := readAvatarDecorationUpdateParams(req)
	if err != nil {
		return nil, err
	}

	service := avatardecoration.New(req.Deps.Pool, req.Deps.Queries)

	before, err := service.FindByID(ctx, decorationID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		// The upstream backend throws an error that its web framework answers
		// with an internal error.
		return nil, apierr.NewInternalError()
	}

	after, err := service.Update(ctx, decorationID, sets)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "updateAvatarDecoration", map[string]any{
		"avatarDecorationId": decorationID,
		"before":             avatarDecorationEntity(before),
		"after":              avatarDecorationEntity(after),
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminAvatarDecorationsDelete takes a decoration of the avatars away.
//
// The rules are the ones of the upstream admin/avatar-decorations/delete
// endpoint.
func adminAvatarDecorationsDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	decorationID, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}

	service := avatardecoration.New(req.Deps.Pool, req.Deps.Queries)

	before, err := service.FindByID(ctx, decorationID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		// The upstream backend throws an error that its web framework answers
		// with an internal error.
		return nil, apierr.NewInternalError()
	}

	if err := service.Delete(ctx, decorationID); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "deleteAvatarDecoration", map[string]any{
		"avatarDecorationId": decorationID,
		"avatarDecoration":   avatarDecorationEntity(before),
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// avatarDecorationPacked renders a decoration of the avatars in the shape that
// the API returns.
func avatarDecorationPacked(d *sqlc.AvatarDecoration) (map[string]any, error) {
	created, err := mid.ParseAID(d.ID)
	if err != nil {
		return nil, fmt.Errorf("endpoints: read the creation time of the decoration: %w", err)
	}

	roles := d.RoleIDsThatCanBeUsedThisDecoration
	if roles == nil {
		roles = []string{}
	}

	return map[string]any{
		"id":                                 d.ID,
		"createdAt":                          isoTime(created),
		"updatedAt":                          nullableISOOf(d.UpdatedAt),
		"name":                               d.Name,
		"description":                        d.Description,
		"url":                                d.URL,
		"roleIdsThatCanBeUsedThisDecoration": roles,
		"category":                           nullableTextOf(d.Category),
	}, nil
}

// avatarDecorationEntity renders a decoration of the avatars in the shape of
// the upstream entity, the way the log of the moderators holds it.
func avatarDecorationEntity(d *sqlc.AvatarDecoration) map[string]any {
	if d == nil {
		return nil
	}

	roles := d.RoleIDsThatCanBeUsedThisDecoration
	if roles == nil {
		roles = []string{}
	}

	return map[string]any{
		"id":                                 d.ID,
		"updatedAt":                          nullableISOOf(d.UpdatedAt),
		"url":                                d.URL,
		"name":                               d.Name,
		"description":                        d.Description,
		"roleIdsThatCanBeUsedThisDecoration": roles,
		"category":                           nullableTextOf(d.Category),
	}
}

// readAvatarDecorationCreateParams reads the parameters of a decoration of the
// avatars to make.
//
// The rules are the ones of the upstream param definition of the
// admin/avatar-decorations/create endpoint.
func readAvatarDecorationCreateParams(req *api.Request) (avatardecoration.CreateOptions, error) {
	var out avatardecoration.CreateOptions

	name, err := requiredTextParam(req.Params, "name")
	if err != nil {
		return out, err
	}
	if name == "" {
		return out, apierr.NewInvalidParamWithReason("name must not be empty")
	}
	out.Name = name

	description, err := requiredTextParam(req.Params, "description")
	if err != nil {
		return out, err
	}
	out.Description = description

	rawURL, err := requiredTextParam(req.Params, "url")
	if err != nil {
		return out, err
	}
	if rawURL == "" {
		return out, apierr.NewInvalidParamWithReason("url must not be empty")
	}
	if !avatarDecorationURLValid(rawURL) {
		return out, apierr.NewInvalidParamWithReason(avatarDecorationURLReason)
	}
	out.URL = rawURL

	roles, ok := stringArrayParam(req.Params, "roleIdsThatCanBeUsedThisDecoration")
	if !ok {
		if req.Params["roleIdsThatCanBeUsedThisDecoration"] != nil {
			return out, apierr.NewInvalidParam()
		}
	}
	out.RoleIDs = roles

	category, err := nullableStringParam(req.Params, "category")
	if err != nil {
		return out, err
	}
	out.Category = category

	return out, nil
}

// readAvatarDecorationUpdateParams reads the parameters of a change of a
// decoration of the avatars.
//
// The rules are the ones of the upstream param definition of the
// admin/avatar-decorations/update endpoint: a parameter that was not sent
// leaves the value alone, a parameter that was sent as null clears the value,
// and a parameter that was sent with a value changes it.
func readAvatarDecorationUpdateParams(req *api.Request) (map[string]any, error) {
	out := map[string]any{}

	for _, name := range []string{"name", "description", "url"} {
		value, err := optionalTextParam(req.Params, name)
		if err != nil {
			return nil, apierr.NewInvalidParamWithReason(name + " must be a text")
		}
		if !value.Set {
			continue
		}
		if value.Null {
			return nil, apierr.NewInvalidParamWithReason(name + " must not be null")
		}
		text, _ := value.Value.(string)
		if name != "description" && text == "" {
			return nil, apierr.NewInvalidParamWithReason(name + " must not be empty")
		}
		if name == "url" && !avatarDecorationURLValid(text) {
			return nil, apierr.NewInvalidParamWithReason(avatarDecorationURLReason)
		}
		out[name] = text
	}

	if raw, present := req.Params["roleIdsThatCanBeUsedThisDecoration"]; present && raw != nil {
		roles, ok := stringArrayParam(req.Params, "roleIdsThatCanBeUsedThisDecoration")
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		out["roleIdsThatCanBeUsedThisDecoration"] = roles
	}

	category, err := optionalTextParam(req.Params, "category")
	if err != nil {
		return nil, err
	}
	if category.Set {
		if category.Null {
			out["category"] = nil
		} else {
			text, _ := category.Value.(string)
			out["category"] = text
		}
	}

	return out, nil
}

// avatarDecorationURLReason is the reason of the refusal of an address of a
// picture that is not one.
const avatarDecorationURLReason = "url must be an address of a picture that begins with http:// or https://"

// avatarDecorationURLValid tells whether the address of the picture of a
// decoration is one that a browser is able to fetch.
//
// The upstream backend asks only for a text that is not empty, and a text that
// is not an address is stored and shown as a picture that never loads; the
// port refuses it and names the reason, so that the one who wrote the request
// is able to fix it.
func avatarDecorationURLValid(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if !parsed.IsAbs() || parsed.Host == "" {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		return true
	default:
		return false
	}
}

// requiredTextParam reads a parameter that must hold a text.
//
// The upstream endpoints refuse a parameter that is missing or that holds
// another kind of value with the invalid parameter error; the port names the
// parameter in the message of the refusal, because the message is what the one
// who wrote the request reads.
func requiredTextParam(params api.Params, name string) (string, error) {
	raw, present := params[name]
	if !present {
		return "", apierr.NewInvalidParamWithReason(name + " is required")
	}
	value, ok := raw.(string)
	if !ok {
		return "", apierr.NewInvalidParamWithReason(name + " must be a text")
	}
	return value, nil
}
