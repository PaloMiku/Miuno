/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/core/apps"
	"github.com/PaloMiku/miuno/internal/core/instance"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the instance.
//
// Every endpoint of the domain names the errors of its own, so the identifiers
// are told apart by the endpoint they belong to.
const (
	errIDPromoNoSuchNote = "d785b897-fcd3-4fe9-8fc3-b85c26e6c932"
)

// instancePing tells the caller that the instance is there.
//
// The rules are the ones of the upstream ping endpoint.
func instancePing(_ context.Context, _ *api.Request) (any, error) {
	return map[string]any{
		"pong": time.Now().UnixMilli(),
	}, nil
}

// instanceTest echoes the parameters of the call.
//
// The rules are the ones of the upstream test endpoint: the answer holds the
// values the caller gave, and the values that have a default hold it.
func instanceTest(_ context.Context, req *api.Request) (any, error) {
	required, ok := req.Params.Bool("required")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	out := map[string]any{
		"required": required,
		"default":  "hello",
	}

	if raw, present := req.Params["string"]; present {
		value, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		out["string"] = value
	}

	// The upstream endpoint reads a value that is null as no value at all,
	// because the default of it is only used when the caller names none.
	if raw, present := req.Params["nullableDefault"]; present {
		if raw == nil {
			out["nullableDefault"] = nil
		} else {
			value, ok := raw.(string)
			if !ok {
				return nil, apierr.NewInvalidParam()
			}
			out["nullableDefault"] = value
		}
	} else {
		out["nullableDefault"] = "hello"
	}

	if raw, present := req.Params["id"]; present {
		value, ok := raw.(string)
		if !ok || !idPattern.MatchString(value) {
			return nil, apierr.NewInvalidParam()
		}
		out["id"] = value
	}

	return out, nil
}

// instanceEndpoints lists the endpoints of the instance.
//
// The rules are the ones of the upstream endpoints endpoint.
func instanceEndpoints(_ context.Context, req *api.Request) (any, error) {
	if req.Deps.Registry == nil {
		return []any{}, nil
	}

	names := req.Deps.Registry.Names()
	out := make([]any, 0, len(names))
	for _, name := range names {
		out = append(out, name)
	}
	return out, nil
}

// instanceOnlineUsersCount tells how many accounts are online.
//
// The rules are the ones of the upstream get-online-users-count endpoint.
func instanceOnlineUsersCount(ctx context.Context, req *api.Request) (any, error) {
	service := req.Deps.Instances

	count, err := service.OnlineUsersCount(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"count": count}, nil
}

// instanceUsernameAvailable tells whether a name of an account is free.
//
// The rules are the ones of the upstream username/available endpoint.
func instanceUsernameAvailable(ctx context.Context, req *api.Request) (any, error) {
	username, ok := req.Params.String("username")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Instances

	available, err := service.UsernameAvailable(ctx, username)
	if err != nil {
		if errors.Is(err, instance.ErrInvalidUsername) {
			return nil, apierr.NewInvalidParam()
		}
		return nil, err
	}
	return map[string]any{"available": available}, nil
}

// instanceEmailAvailable tells whether an address of mail is free.
//
// The rules are the ones of the upstream email-address/available endpoint.
func instanceEmailAvailable(ctx context.Context, req *api.Request) (any, error) {
	address, ok := req.Params.String("emailAddress")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Instances

	available, reason, err := service.EmailAvailable(ctx, address)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"available": available,
		"reason":    reason,
	}, nil
}

// instanceMyApps lists the applications of the account of the caller.
//
// The rules are the ones of the upstream my/apps endpoint.
func instanceMyApps(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	limit, offset, err := readUsersLimitOffset(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Instances

	applications, err := service.Apps(ctx, me.ID, limit, offset)
	if err != nil {
		return nil, err
	}

	appsService := req.Deps.Apps
	out := []any{}
	for i := range applications {
		packed, err := appsService.Pack(ctx, &applications[i], apps.PackOptions{Me: me})
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// instancePinnedUsers lists the accounts the instance pins.
//
// The rules are the ones of the upstream pinned-users endpoint.
func instancePinnedUsers(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Instances

	accounts, err := service.PinnedUsers(ctx)
	if err != nil {
		return nil, err
	}

	usersService := req.Deps.Users
	out := []any{}
	for _, account := range accounts {
		packed, err := usersService.Pack(ctx, account, user.PackOptions{
			Schema: user.SchemaDetailed,
			Me:     me,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// instanceStats tells what the instance holds.
//
// The rules are the ones of the upstream stats endpoint.
func instanceStats(ctx context.Context, req *api.Request) (any, error) {
	service := req.Deps.Instances

	stats, err := service.Stats(ctx)
	if err != nil {
		return nil, err
	}
	return stats, nil
}

// instancePromoRead tells that the caller has read the note of a promotion.
//
// The rules are the ones of the upstream promo/read endpoint.
func instancePromoRead(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Instances

	if err := service.PromoRead(ctx, me, noteID); err != nil {
		if errors.Is(err, instance.ErrNoSuchNote) {
			return nil, newInstanceError("No such note.", "NO_SUCH_NOTE", errIDPromoNoSuchNote)
		}
		return nil, err
	}

	return nil, nil
}

// instanceEmoji shows a custom emoji of the instance.
//
// The rules are the ones of the upstream emoji endpoint.
func instanceEmoji(ctx context.Context, req *api.Request) (any, error) {
	name, ok := req.Params.String("name")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Instances

	packed, err := service.Emoji(ctx, name)
	if err != nil {
		if errors.Is(err, instance.ErrNoSuchEmoji) {
			// The upstream implementation looks the emoji up with a method
			// that throws when there is none, which its framework answers
			// with an internal error.
			return nil, apierr.NewInternalError()
		}
		return nil, err
	}
	return packed, nil
}

// instanceAvatarDecorations lists the decorations of the avatars of the
// instance.
//
// The rules are the ones of the upstream get-avatar-decorations endpoint.
func instanceAvatarDecorations(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Instances

	decorations, err := service.AvatarDecorations(ctx, me)
	if err != nil {
		return nil, err
	}
	return decorations, nil
}

// instanceRetention lists the aggregations of the retention of the instance.
//
// The rules are the ones of the upstream retention endpoint.
func instanceRetention(ctx context.Context, req *api.Request) (any, error) {
	service := req.Deps.Instances

	aggregations, err := service.Retention(ctx)
	if err != nil {
		return nil, err
	}
	return aggregations, nil
}

// newInstanceError renders an error of the endpoints of the instance.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newInstanceError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
