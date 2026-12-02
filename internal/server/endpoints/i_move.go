/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/accountmove"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the move endpoint.
//
// The upstream backend declares them in the meta of the endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDDestinationAccountForbids = "b5c90186-4ab0-49c8-9bba-a1f766282ba4"
	errIDRootForbidden             = "4362e8dc-731f-4ad8-a694-be2a88922a24"
	errIDNoSuchUserMove            = "fcd2eef9-a9b2-4c4f-8624-038099e90aa5"
	errIDAlreadyMoved              = "b234a14e-9ebe-4581-8000-074b3c215962"
	errIDUriNullMove               = "bf326f31-d430-4f97-9933-5d61e4d48a23"
)

// iMove moves the account of the caller to another account of this instance.
//
// The rules are the ones of the upstream i/move endpoint.
//
// The upstream backend moves an account to an account of another instance as
// well. The port moves an account to an account of this instance only, so
// that the account keeps its followers and its notes here.
func iMove(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	// The account the account of the caller moves to.
	name, ok := req.Params.String("moveToAccount")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	if name == "" {
		return nil, newMoveError("No such user.", "NO_SUCH_USER", errIDNoSuchUserMove)
	}

	// The first account of the instance may not move.
	instance, err := meta.Load(ctx, req.Deps.Pool)
	if err != nil {
		return nil, err
	}
	if instance.RootUserID != nil && *instance.RootUserID == me.ID {
		return nil, newMoveError("The root can't migrate.", "NOT_ROOT_FORBIDDEN", errIDRootForbidden)
	}

	// An account that moved already may not move again.
	if me.MovedToURI != nil {
		return nil, newMoveError("Account was already moved to another account.", "ALREADY_MOVED", errIDAlreadyMoved)
	}

	service := req.Deps.Users

	// The upstream backend resolves the destination account with the service
	// `RemoteUserResolveService`, and it accepts an account of another
	// instance as the destination.
	dst, err := resolveAcct(ctx, req, service, name)
	if err != nil {
		return nil, err
	}
	if dst == nil {
		return nil, newMoveError("No such user.", "NO_SUCH_USER", errIDNoSuchUserMove)
	}

	// The destination account must name the account of the caller as one of
	// the accounts it is known as, and it must not have moved itself.
	//
	// The upstream backend looks for the address of the caller in the list of
	// the destination account, so that the list may hold the address of the
	// caller with more than the address of it.
	from := service.URIOf(me.ID)
	allowed := false
	for _, knownAs := range sqlc.SplitSimpleArray(dst.AlsoKnownAs) {
		if strings.Contains(knownAs, from) {
			allowed = true
			break
		}
	}
	if !allowed || dst.MovedToURI != nil {
		return nil, newMoveError(
			"Destination account doesn't have proper 'Known As' alias, or has already moved.",
			"DESTINATION_ACCOUNT_FORBIDS", errIDDestinationAccountForbids)
	}

	moved, err := req.Deps.AccountMoves.Move(ctx, me, dst)
	if err != nil {
		if errors.Is(err, accountmove.ErrNoDestinationURI) {
			return nil, newMoveError(
				"User ActivityPup URI is null.", "URI_NULL", errIDUriNullMove)
		}
		return nil, err
	}

	return moved, nil
}

// newMoveError renders an error of the move endpoint.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newMoveError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: 400,
	}
}
