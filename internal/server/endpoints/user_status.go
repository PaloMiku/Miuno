/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"time"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// miunoUserStatusUpdate writes the status of the caller: the emoji, the
// short name, the moment it ends at and the presence it chose by hand.
//
// The upstream backend has no endpoint of the kind, so it lives in the
// namespace of the port.
func miunoUserStatusUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	emoji, _ := req.Params.String("emoji")
	text, _ := req.Params.String("text")
	presence, _ := req.Params.String("presence")

	var expiresAt *time.Time
	if raw, ok := req.Params.String("expiresAt"); ok && raw != "" {
		moment, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return nil, apierr.NewInvalidParamWithReason("the moment the status ends at is a date")
		}
		expiresAt = &moment
	} else if millis, ok := req.Params.Int("expiresAt"); ok && millis != 0 {
		moment := time.UnixMilli(int64(millis))
		expiresAt = &moment
	}

	// An empty name and an empty emoji leave nothing to show, so the call is
	// a clearing of the status rather than a writing of one.
	service := req.Deps.UserStatuses
	if text == "" && emoji == "" {
		if err := service.Clear(ctx, me.ID); err != nil {
			return nil, err
		}
		return map[string]any{"cleared": true}, nil
	}

	if presence == "" {
		// A call that does not name a presence keeps the one the account
		// chose before, so the client may write a status alone.
		current, err := service.Of(ctx, me.ID)
		if err != nil {
			return nil, err
		}
		if current != nil {
			presence = current.Presence
		} else {
			presence = sqlc.PresenceOnline
		}
	}

	status, err := service.Set(ctx, me.ID, emoji, text, presence, expiresAt)
	if err != nil {
		return nil, err
	}

	// Invisibility is the hideOnlineStatus of the account, not a state of
	// its own: the switch of the settings screen and the presence menu are
	// the one switch. Choosing invisibility sets it; leaving invisibility
	// takes it away.
	hide := presence == sqlc.PresenceInvisibility
	if err := req.Deps.Queries.UserHideOnlineStatusSet(ctx, sqlc.UserHideOnlineStatusSetParams{
		ID:   me.ID,
		Hide: hide,
	}); err != nil {
		return nil, err
	}

	return map[string]any{"status": packUserStatus(status)}, nil
}

// packUserStatus renders a status the way the API answers.
func packUserStatus(status *sqlc.UserStatus) map[string]any {
	return map[string]any{
		"emoji":     status.Emoji,
		"text":      status.Text,
		"expiresAt": status.ExpiresAt,
		"presence":  status.Presence,
	}
}
