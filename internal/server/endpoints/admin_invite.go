/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"time"

	"github.com/PaloMiku/miuno/internal/core/invite"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the invitation codes of the
// administration.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDAdminInviteInvalidDateTime = "f1380b15-3760-4c6c-a1db-5c3aaf1cbd49"
)

// adminInviteCreate makes invitation codes.
//
// The rules are the ones of the upstream admin/invite/create endpoint: the
// caller makes the codes, and a moment of the end that the upstream backend
// cannot read is refused.
func adminInviteCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	count, err := readAdminInviteCountParams(req)
	if err != nil {
		return nil, err
	}

	var expiresAt *time.Time
	raw, present := req.Params["expiresAt"]
	if present && raw != nil {
		text, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		moment, err := parseDateTime(text)
		if err != nil {
			return nil, newAdminError("Invalid date-time format", "INVALID_DATE_TIME", errIDAdminInviteInvalidDateTime)
		}
		expiresAt = &moment
	}

	service := req.Deps.Invites

	tickets := make([]any, 0, count)
	created := make([]any, 0, count)
	for i := 0; i < count; i++ {
		ticket, err := service.Create(ctx, invite.CreateOptions{
			CreatedByID: me.ID,
			ExpiresAt:   expiresAt,
		})
		if err != nil {
			return nil, err
		}

		packed, err := service.Pack(ctx, ticket, invite.PackOptions{Me: me})
		if err != nil {
			return nil, err
		}

		tickets = append(tickets, packed)
		created = append(created, ticket)
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "createInvitation", map[string]any{
		"invitations": created,
	}); err != nil {
		return nil, err
	}

	return tickets, nil
}

// adminInviteList lists the invitation codes of the instance.
//
// The rules are the ones of the upstream admin/invite/list endpoint: the list
// holds every code of the instance, unless the caller asks for the ones of
// another kind.
func adminInviteList(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := readAdminInviteListParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Invites

	tickets, err := service.AdminList(ctx, opts)
	if err != nil {
		return nil, err
	}

	packed, err := service.PackMany(ctx, tickets, invite.PackOptions{Me: me})
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(packed))
	for _, ticket := range packed {
		out = append(out, ticket)
	}
	return out, nil
}

// readAdminInviteCountParams reads the number of the invitation codes that the
// caller makes.
//
// The rules are the ones of the upstream param definition of the
// admin/invite/create endpoint.
func readAdminInviteCountParams(req *api.Request) (int, error) {
	raw, present := req.Params["count"]
	if !present {
		return 1, nil
	}

	value, ok := raw.(float64)
	if !ok || value < 1 || value > 100 {
		return 0, apierr.NewInvalidParam()
	}
	return int(value), nil
}

// readAdminInviteListParams reads the parameters of a list of the invitation
// codes of the administration.
//
// The rules are the ones of the upstream param definition of the
// admin/invite/list endpoint.
func readAdminInviteListParams(req *api.Request) (invite.AdminListOptions, error) {
	out := invite.AdminListOptions{Type: "all", Limit: 30}

	kind, err := enumParam(req.Params, "type", "all", "unused", "used", "expired", "all")
	if err != nil {
		return out, err
	}
	out.Type = kind

	if raw, present := req.Params["sort"]; present {
		value, ok := raw.(string)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		switch value {
		case "+createdAt", "-createdAt", "+usedAt", "-usedAt":
			out.Sort = value
		default:
			return out, apierr.NewInvalidParam()
		}
	}

	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return out, apierr.NewInvalidParam()
		}
		out.Limit = int(limit)
	}

	if raw, present := req.Params["offset"]; present {
		offset, ok := raw.(float64)
		if !ok || offset < 0 {
			return out, apierr.NewInvalidParam()
		}
		out.Offset = int(offset)
	}

	return out, nil
}

// parseDateTime reads a moment out of a text.
//
// The rules are the ones of the upstream Date.parse: a text of a moment with a
// zone is read as it names it, a text of a moment without a zone is read as a
// moment of the zone of the server, and a text of a day is read as the first
// moment of the day.
func parseDateTime(text string) (time.Time, error) {
	if text == "" {
		return time.Time{}, errInvalidDateTime
	}

	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000Z0700",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
	} {
		if moment, err := time.Parse(layout, text); err == nil {
			return moment, nil
		}
	}

	if moment, err := time.Parse("2006-01-02", text); err == nil {
		return moment, nil
	}

	return time.Time{}, errInvalidDateTime
}

// errInvalidDateTime marks a text that is no moment.
var errInvalidDateTime = errors.New("endpoints: the text is no moment")
