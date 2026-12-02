/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"

	"github.com/PaloMiku/miuno/internal/core/reversi"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the reversi endpoints.
const (
	errIDNoSuchUserReversiMatch     = "0b4f0559-b484-4e31-9581-3f73cee89b28"
	errIDYourselfReversiMatch       = "96fd7bd6-d2bc-426c-a865-d055dcd2828e"
	errIDNoSuchGameReversiShow      = "f13a03db-fae1-46c9-87f3-43c8165419e1"
	errIDNoSuchGameReversiSurrender = "ace0b11f-e0a6-4076-a30d-e8284c81b2df"
	errIDAlreadyEndedReversi        = "6c2ad4a6-cbf1-4a5b-b187-b772826cfc6d"
	errIDAccessDeniedReversi        = "6e04164b-a992-4c93-8489-2123069973e1"
	errIDNoSuchGameReversiVerify    = "8fb05624-b525-43dd-90f7-511852bdfeee"
)

// reversiCancelMatch withdraws the invitation of the caller.
//
// The rules are the ones of the upstream reversi/cancel-match endpoint: the
// invitation to one account is withdrawn when the caller names it, and the
// request to play anybody is withdrawn otherwise.
func reversiCancelMatch(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	targetID, err := idParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}
	if targetID != nil {
		req.Deps.Reversi.CancelMatchSpecific(me.ID, *targetID)
		return nil, nil
	}

	req.Deps.Reversi.CancelMatchAny(me.ID)
	return nil, nil
}

// reversiGames answers a page of games.
//
// The rules are the ones of the upstream reversi/games endpoint: a caller who
// asks for its own games reads the games it plays, started or not; every other
// caller reads the started games.
func reversiGames(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	limit, err := limitParam(req)
	if err != nil {
		return nil, err
	}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return nil, err
	}
	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}
	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return nil, err
	}
	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return nil, err
	}
	mine, _ := req.Params.Bool("my")

	opts := reversi.ListOptions{
		Limit:     limit,
		SinceID:   sinceID,
		UntilID:   untilID,
		SinceDate: sinceDate,
		UntilDate: untilDate,
	}
	if mine && me != nil {
		opts.Mine = true
		opts.UserID = me.ID
	}

	games, err := req.Deps.Reversi.Games(ctx, opts)
	if err != nil {
		return nil, err
	}
	return req.Deps.Reversi.PackLiteMany(ctx, games)
}

// reversiInvitations answers the accounts that asked the caller to play.
func reversiInvitations(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	ids := req.Deps.Reversi.Invitations(me.ID)
	if len(ids) == 0 {
		return []any{}, nil
	}

	accounts, err := req.Deps.Users.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*sqlc.User, len(accounts))
	for _, account := range accounts {
		byID[account.ID] = account
	}

	out := make([]any, 0, len(ids))
	for _, id := range ids {
		account := byID[id]
		if account == nil {
			continue
		}
		packed, err := req.Deps.Users.Pack(ctx, account, user.PackOptions{Schema: user.SchemaLite, Me: me})
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// reversiMatch matches the caller with an account, or with anybody.
func reversiMatch(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	targetID, err := idParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}
	if targetID != nil && *targetID == me.ID {
		return nil, newAccountError("Target user is yourself.", "TARGET_IS_YOURSELF", errIDYourselfReversiMatch)
	}

	noIrregularRules := false
	if value, ok := req.Params.Bool("noIrregularRules"); ok {
		noIrregularRules = value
	}
	multiple := false
	if value, ok := req.Params.Bool("multiple"); ok {
		multiple = value
	}

	var game *sqlc.ReversiGame
	if targetID != nil {
		target, err := req.Deps.Users.FindByID(ctx, *targetID)
		if err != nil {
			return nil, err
		}
		if target == nil {
			return nil, newAccountError("No such user.", "NO_SUCH_USER", errIDNoSuchUserReversiMatch)
		}
		game, err = req.Deps.Reversi.MatchSpecificUser(ctx, me, target, multiple)
		if err != nil {
			return nil, err
		}
	} else {
		game, err = req.Deps.Reversi.MatchAnyUser(ctx, me, noIrregularRules, multiple)
		if err != nil {
			return nil, err
		}
	}

	if game == nil {
		return nil, nil
	}
	return req.Deps.Reversi.PackDetailed(ctx, game)
}

// reversiShowGame answers one game.
func reversiShowGame(ctx context.Context, req *api.Request) (any, error) {
	gameID, err := requiredIDParam(req.Params, "gameId")
	if err != nil {
		return nil, err
	}

	game, err := req.Deps.Reversi.Get(ctx, gameID)
	if err != nil {
		return nil, err
	}
	if game == nil {
		return nil, newAccountError("No such game.", "NO_SUCH_GAME", errIDNoSuchGameReversiShow)
	}
	return req.Deps.Reversi.PackDetailed(ctx, game)
}

// reversiSurrender ends a game with the other player as the winner.
func reversiSurrender(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	gameID, err := requiredIDParam(req.Params, "gameId")
	if err != nil {
		return nil, err
	}

	err = req.Deps.Reversi.Surrender(ctx, gameID, me.ID)
	switch {
	case errors.Is(err, reversi.ErrNoSuchGame):
		return nil, newAccountError("No such game.", "NO_SUCH_GAME", errIDNoSuchGameReversiSurrender)
	case errors.Is(err, reversi.ErrGameEnded):
		return nil, newAccountError("That game has already ended.", "ALREADY_ENDED", errIDAlreadyEndedReversi)
	case errors.Is(err, reversi.ErrAccessDenied):
		return nil, newAccountError("Access denied.", "ACCESS_DENIED", errIDAccessDeniedReversi)
	case err != nil:
		return nil, err
	}
	return nil, nil
}

// reversiVerify checks the checksum of a game.
func reversiVerify(ctx context.Context, req *api.Request) (any, error) {
	gameID, err := requiredIDParam(req.Params, "gameId")
	if err != nil {
		return nil, err
	}
	crc, ok := req.Params.String("crc32")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	game, err := req.Deps.Reversi.CheckCRC(ctx, gameID, crc)
	switch {
	case errors.Is(err, reversi.ErrNoSuchGame):
		return nil, newAccountError("No such game.", "NO_SUCH_GAME", errIDNoSuchGameReversiVerify)
	case err != nil:
		return nil, err
	case game == nil:
		return map[string]any{"desynced": false}, nil
	}

	packed, err := req.Deps.Reversi.PackDetailed(ctx, game)
	if err != nil {
		return nil, err
	}
	return map[string]any{"desynced": true, "game": packed}, nil
}
