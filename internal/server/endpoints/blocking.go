/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"time"

	"github.com/PaloMiku/miuno/internal/core/blocking"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the block endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchUserBlockCreate   = "7cc4f851-e2f1-4621-9633-ec9e1d00c01e"
	errIDBlockeeIsYourselfCreate = "88b19138-f28d-42c0-8499-6a31bbd0fdc6"
	errIDAlreadyBlocking         = "787fed64-acb9-464a-82eb-afbd745b9614"
	errIDNoSuchUserBlockDelete   = "8621d8bf-c358-4303-a066-5ea78610eb3f"
	errIDBlockeeIsYourselfDelete = "06f6fac6-524b-473c-a354-e97a40ae6eac"
	errIDNotBlocking             = "291b2efa-60c6-45c0-9f6a-045c8f9b02cd"
)

// blockingCreate makes the caller block another user.
//
// The rules are the ones of the upstream blocking/create endpoint.
func blockingCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	blockeeID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	if me.ID == blockeeID {
		return nil, newAccountError("Blockee is yourself.", "BLOCKEE_IS_YOURSELF", errIDBlockeeIsYourselfCreate)
	}

	blockee, err := findUser(ctx, req, blockeeID)
	if err != nil {
		return nil, err
	}
	if blockee == nil {
		return nil, newAccountError("No such user.", "NO_SUCH_USER", errIDNoSuchUserBlockCreate)
	}

	service := req.Deps.Blockings

	exists, err := service.Exists(ctx, me.ID, blockee.ID)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, newAccountError("You are already blocking that user.", "ALREADY_BLOCKING", errIDAlreadyBlocking)
	}

	if err := service.Block(ctx, me, blockee); err != nil {
		return nil, err
	}

	return req.Deps.Users.Pack(ctx, blockee, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     me,
	})
}

// blockingDelete makes the caller stop blocking another user.
//
// The rules are the ones of the upstream blocking/delete endpoint.
func blockingDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	blockeeID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	if me.ID == blockeeID {
		return nil, newAccountError("Blockee is yourself.", "BLOCKEE_IS_YOURSELF", errIDBlockeeIsYourselfDelete)
	}

	blockee, err := findUser(ctx, req, blockeeID)
	if err != nil {
		return nil, err
	}
	if blockee == nil {
		return nil, newAccountError("No such user.", "NO_SUCH_USER", errIDNoSuchUserBlockDelete)
	}

	service := req.Deps.Blockings

	exists, err := service.Exists(ctx, me.ID, blockee.ID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, newAccountError("You are not blocking that user.", "NOT_BLOCKING", errIDNotBlocking)
	}

	if err := service.Unblock(ctx, me, blockee); err != nil {
		return nil, err
	}

	return req.Deps.Users.Pack(ctx, blockee, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     me,
	})
}

// blockingList answers with the accounts the caller blocks.
//
// The rules are the ones of the upstream blocking/list endpoint.
func blockingList(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	page, err := readListPage(req, 30)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Blockings

	blockings, err := service.List(ctx, blocking.ListOptions{
		BlockerID: me.ID,
		SinceID:   page.sinceID,
		UntilID:   page.untilID,
		SinceDate: page.sinceDate,
		UntilDate: page.untilDate,
		Limit:     page.limit,
	})
	if err != nil {
		return nil, err
	}

	out, err := service.PackMany(ctx, blockings, me)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// listPageParams holds the pagination of a list.
type listPageParams struct {
	// sinceID is the identifier of the newest row of the list.
	sinceID *string
	// untilID is the identifier of the oldest row of the list.
	untilID *string
	// sinceDate is the moment of the newest row of the list.
	sinceDate *time.Time
	// untilDate is the moment of the oldest row of the list.
	untilDate *time.Time
	// limit is the number of rows the list holds.
	limit int
}

// readListPage reads the pagination of a list.
//
// The rules are the ones of the upstream param definitions: the limit is
// between one and a hundred rows.
func readListPage(req *api.Request, defaultLimit int) (listPageParams, error) {
	out := listPageParams{limit: defaultLimit}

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
