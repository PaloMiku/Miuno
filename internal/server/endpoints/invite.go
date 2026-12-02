/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/core/invite"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the invite endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDExceededCreateLimit = "8b165dd3-6f37-4557-8db1-73175d63c641"
	errIDNoSuchInviteCode    = "cd4f9ae4-7854-4e3e-8df9-c296f051e634"
	errIDCantDeleteInvite    = "ff17af39-000c-4d4e-abdf-848fa30fc1ce"
	errIDInviteAccessDenied  = "5eb8d909-2540-4970-90b8-dd6f86088121"
)

// inviteCreate makes a new invitation code.
//
// The rules are the ones of the upstream invite/create endpoint: the caller
// needs the policy of the role that allows to invite, and the number of the
// codes it made in the last cycle is counted.
func inviteCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	policies, err := req.Deps.Users.Policies(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	limit := policyNumber(policies, "inviteLimit")
	if limit > 0 {
		service := req.Deps.Invites

		count, err := service.CountInCycle(ctx, me.ID, int(policyNumber(policies, "inviteLimitCycle")))
		if err != nil {
			return nil, err
		}
		if float64(count) >= limit {
			return nil, newInviteError(
				"You have exceeded the limit for creating an invitation code.",
				"EXCEEDED_LIMIT_OF_CREATE_INVITE_CODE", errIDExceededCreateLimit)
		}
	}

	var expiresAt *time.Time
	if expiration := policyNumber(policies, "inviteExpirationTime"); expiration > 0 {
		moment := time.Now().Add(time.Duration(expiration) * time.Minute)
		expiresAt = &moment
	}

	service := req.Deps.Invites

	ticket, err := service.Create(ctx, invite.CreateOptions{
		CreatedByID: me.ID,
		ExpiresAt:   expiresAt,
	})
	if err != nil {
		return nil, err
	}

	return service.Pack(ctx, ticket, invite.PackOptions{Me: me})
}

// inviteDelete takes an invitation code away.
//
// The rules are the ones of the upstream invite/delete endpoint: the caller
// may only take away its own codes, and a code that was used stays where it
// is unless a moderator takes it away.
func inviteDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	inviteID, err := requiredIDParam(req.Params, "inviteId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Invites

	ticket, err := service.FindByID(ctx, inviteID)
	if err != nil {
		return nil, err
	}
	if ticket == nil {
		return nil, newInviteError("No such invite code.", "NO_SUCH_INVITE_CODE", errIDNoSuchInviteCode)
	}

	accounts := req.Deps.Users

	isModerator, err := accounts.IsModerator(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	if (ticket.CreatedByID == nil || *ticket.CreatedByID != me.ID) && !isModerator {
		return nil, newInviteError("Access denied.", "ACCESS_DENIED", errIDInviteAccessDenied)
	}

	if sqlc.HasMoment(ticket.UsedAt) && !isModerator {
		return nil, newInviteError("You can't delete this invite code.", "CAN_NOT_DELETE_INVITE_CODE", errIDCantDeleteInvite)
	}

	if err := service.Delete(ctx, ticket.ID); err != nil {
		return nil, err
	}

	return nil, nil
}

// inviteLimit tells how many invitation codes the caller may still make.
//
// The rules are the ones of the upstream invite/limit endpoint: a caller
// without a limit gets no answer at all.
func inviteLimit(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	policies, err := req.Deps.Users.Policies(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	limit := policyNumber(policies, "inviteLimit")
	if limit <= 0 {
		return map[string]any{"remaining": nil}, nil
	}

	service := req.Deps.Invites

	count, err := service.CountInCycle(ctx, me.ID, int(policyNumber(policies, "inviteLimitCycle")))
	if err != nil {
		return nil, err
	}

	remaining := limit - float64(count)
	if remaining < 0 {
		remaining = 0
	}

	return map[string]any{"remaining": remaining}, nil
}

// inviteList returns the invitation codes of the caller.
//
// The rules are the ones of the upstream invite/list endpoint: the list holds
// the codes of the caller alone.
func inviteList(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	page, err := readInvitePageParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Invites

	tickets, err := service.List(ctx, invite.ListOptions{
		CreatedByID: me.ID,
		SinceID:     page.sinceID,
		UntilID:     page.untilID,
		SinceDate:   page.sinceDate,
		UntilDate:   page.untilDate,
		Limit:       page.limit,
	})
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

// invitePageParams holds the pagination of the lists of the invite domain.
type invitePageParams struct {
	// sinceID is the identifier of the newest code of the list.
	sinceID *string
	// untilID is the identifier of the oldest code of the list.
	untilID *string
	// sinceDate is the moment of the newest code of the list.
	sinceDate *time.Time
	// untilDate is the moment of the oldest code of the list.
	untilDate *time.Time
	// limit is the number of codes the list holds.
	limit int
}

// readInvitePageParams reads the pagination of a list of the invite domain.
//
// The rules are the ones of the upstream param definitions.
func readInvitePageParams(req *api.Request) (invitePageParams, error) {
	out := invitePageParams{limit: 30}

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

// newInviteError renders an error of the invite endpoints.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newInviteError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
