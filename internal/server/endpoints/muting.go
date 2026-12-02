/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"time"

	"github.com/PaloMiku/miuno/internal/core/muting"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the mute endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchUserMuteCreate     = "6fef56f3-e765-4957-88e5-c6f65329b8a5"
	errIDMuteeIsYourselfCreate    = "a4619cb2-5f23-484b-9301-94c903074e10"
	errIDAlreadyMuting            = "7e7359cb-160c-4956-b08f-4d1c653cd007"
	errIDNoSuchUserMuteDelete     = "b851d00b-8ab1-4a56-8b1b-e24187cb48ef"
	errIDMuteeIsYourselfDelete    = "f428b029-6b39-4d48-a1d2-cc1ae6dd5cf9"
	errIDNotMuting                = "5467d020-daa9-4553-81e1-135c0c35a96d"
	errIDNoSuchUserRenoteCreate   = "5e0a5dff-1e94-4202-87ae-4d9c89eb2271"
	errIDMuteeIsYourselfRenote    = "37285718-52f7-4aef-b7de-c38b8e8a8420"
	errIDAlreadyRenoteMuting      = "ccfecbe4-1f1c-4fc2-8a3d-c3ffee61cb7b"
	errIDNoSuchUserRenoteDelete   = "9b6728cf-638c-4aa1-bedb-e07d8101474d"
	errIDMuteeIsYourselfRenoteDel = "619b1314-0850-4597-a242-e245f3da42af"
	errIDNotRenoteMuting          = "2e4ef874-8bf0-4b4b-b069-4598f6d05817"
)

// muteCreate makes the caller mute another user.
//
// The rules are the ones of the upstream mute/create endpoint.
//
// A mute that ends in the past is not written down, the way the upstream
// endpoint does it.
func muteCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	muteeID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	if me.ID == muteeID {
		return nil, newAccountError("Mutee is yourself.", "MUTEE_IS_YOURSELF", errIDMuteeIsYourselfCreate)
	}

	mutee, err := findUser(ctx, req, muteeID)
	if err != nil {
		return nil, err
	}
	if mutee == nil {
		return nil, newAccountError("No such user.", "NO_SUCH_USER", errIDNoSuchUserMuteCreate)
	}

	service := req.Deps.Mutings

	exists, err := service.Exists(ctx, me.ID, mutee.ID)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, newAccountError("You are already muting that user.", "ALREADY_MUTING", errIDAlreadyMuting)
	}

	var expiresAt *time.Time
	if raw, present := req.Params["expiresAt"]; present && raw != nil {
		moment, ok := raw.(float64)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		if moment <= float64(time.Now().UnixMilli()) {
			// The upstream endpoint returns without doing anything when the
			// mute ends in the past.
			return nil, nil
		}
		at := time.UnixMilli(int64(moment))
		expiresAt = &at
	}

	if err := service.Mute(ctx, me, mutee, expiresAt); err != nil {
		return nil, err
	}
	return nil, nil
}

// muteDelete makes the caller stop muting another user.
//
// The rules are the ones of the upstream mute/delete endpoint.
func muteDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	muteeID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	if me.ID == muteeID {
		return nil, newAccountError("Mutee is yourself.", "MUTEE_IS_YOURSELF", errIDMuteeIsYourselfDelete)
	}

	mutee, err := findUser(ctx, req, muteeID)
	if err != nil {
		return nil, err
	}
	if mutee == nil {
		return nil, newAccountError("No such user.", "NO_SUCH_USER", errIDNoSuchUserMuteDelete)
	}

	service := req.Deps.Mutings

	muting, err := service.Find(ctx, me.ID, mutee.ID)
	if err != nil {
		return nil, err
	}
	if muting == nil {
		return nil, newAccountError("You are not muting that user.", "NOT_MUTING", errIDNotMuting)
	}

	if err := service.Unmute(ctx, me.ID, mutee.ID); err != nil {
		return nil, err
	}
	return nil, nil
}

// muteList answers with the accounts the caller mutes.
//
// The rules are the ones of the upstream mute/list endpoint.
func muteList(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	page, err := readListPage(req, 30)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Mutings

	mutings, err := service.List(ctx, muting.ListOptions{
		MuterID:   me.ID,
		SinceID:   page.sinceID,
		UntilID:   page.untilID,
		SinceDate: page.sinceDate,
		UntilDate: page.untilDate,
		Limit:     page.limit,
	})
	if err != nil {
		return nil, err
	}

	out, err := service.PackMany(ctx, mutings, me)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// renoteMuteCreate makes the caller mute the renotes of another user.
//
// The rules are the ones of the upstream renote-mute/create endpoint.
func renoteMuteCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	muteeID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	if me.ID == muteeID {
		return nil, newAccountError("Mutee is yourself.", "MUTEE_IS_YOURSELF", errIDMuteeIsYourselfRenote)
	}

	mutee, err := findUser(ctx, req, muteeID)
	if err != nil {
		return nil, err
	}
	if mutee == nil {
		return nil, newAccountError("No such user.", "NO_SUCH_USER", errIDNoSuchUserRenoteCreate)
	}

	service := req.Deps.Mutings

	exists, err := service.RenoteExists(ctx, me.ID, mutee.ID)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, newAccountError("You are already muting that user.", "ALREADY_MUTING", errIDAlreadyRenoteMuting)
	}

	if err := service.RenoteMute(ctx, me, mutee); err != nil {
		return nil, err
	}
	return nil, nil
}

// renoteMuteDelete makes the caller stop muting the renotes of another user.
//
// The rules are the ones of the upstream renote-mute/delete endpoint.
func renoteMuteDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	muteeID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	if me.ID == muteeID {
		return nil, newAccountError("Mutee is yourself.", "MUTEE_IS_YOURSELF", errIDMuteeIsYourselfRenoteDel)
	}

	mutee, err := findUser(ctx, req, muteeID)
	if err != nil {
		return nil, err
	}
	if mutee == nil {
		return nil, newAccountError("No such user.", "NO_SUCH_USER", errIDNoSuchUserRenoteDelete)
	}

	service := req.Deps.Mutings

	muting, err := service.RenoteFind(ctx, me.ID, mutee.ID)
	if err != nil {
		return nil, err
	}
	if muting == nil {
		return nil, newAccountError("You are not muting that user.", "NOT_MUTING", errIDNotRenoteMuting)
	}

	if err := service.RenoteUnmute(ctx, me.ID, mutee.ID); err != nil {
		return nil, err
	}
	return nil, nil
}

// renoteMuteList answers with the accounts whose renotes the caller mutes.
//
// The rules are the ones of the upstream renote-mute/list endpoint.
func renoteMuteList(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	page, err := readListPage(req, 30)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Mutings

	mutings, err := service.RenoteList(ctx, muting.ListOptions{
		MuterID:   me.ID,
		SinceID:   page.sinceID,
		UntilID:   page.untilID,
		SinceDate: page.sinceDate,
		UntilDate: page.untilDate,
		Limit:     page.limit,
	})
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(mutings))
	for _, item := range mutings {
		packed, err := service.RenotePack(ctx, item, me)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}
