/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/PaloMiku/miuno/internal/core/bubblegame"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// errIDInvalidSeed is the identifier of the error of bubble-game/register.
const errIDInvalidSeed = "eb627bc7-574b-4a52-a860-3c3eae772b88"

// bubbleGameRanking returns the ten best records of a game mode.
//
// The rules are the ones of the upstream bubble-game/ranking endpoint: the
// ranking holds the records of the last seven days, the score orders them,
// and the answer carries the account of each record in the light form. The
// endpoint reads no caller: the upstream one packs the accounts with no
// viewer either.
func bubbleGameRanking(ctx context.Context, req *api.Request) (any, error) {
	gameMode, ok := req.Params.String("gameMode")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	records, err := req.Deps.BubbleGames.Ranking(ctx, gameMode, time.Now())
	if err != nil {
		return nil, err
	}
	return packBubbleGameRecords(ctx, req, records)
}

// bubbleGameRegister writes a record of the caller.
//
// The rules are the ones of the upstream bubble-game/register endpoint: the
// seed names the moment the game started, and a seed in the future or older
// than five hours is refused.
func bubbleGameRegister(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	score, ok := req.Params.Int("score")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	seed, ok := req.Params.String("seed")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	gameMode, ok := req.Params.String("gameMode")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	gameVersion, ok := req.Params.Int("gameVersion")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	logs, err := bubbleGameLogsParam(req.Params)
	if err != nil {
		return nil, err
	}

	record := bubblegame.Record{
		Score:       int32(score),
		Seed:        seed,
		Logs:        logs,
		GameMode:    gameMode,
		GameVersion: int32(gameVersion),
	}

	err = req.Deps.BubbleGames.Register(ctx, me.ID, record, time.Now())
	if errors.Is(err, bubblegame.ErrInvalidSeed) {
		return nil, newAccountError("Provided seed is invalid.", "INVALID_SEED", errIDInvalidSeed)
	}
	if err != nil {
		return nil, err
	}
	return nil, nil
}

// bubbleGameLogsParam reads the log of the moves of a game.
//
// The schema of the endpoint says a list of lists of numbers, and the table
// of the parameters cannot say the shape of the elements, so the shape is
// held here.
func bubbleGameLogsParam(params api.Params) ([]byte, error) {
	raw, present := params["logs"]
	if !present {
		return nil, apierr.NewInvalidParam()
	}
	entries, ok := raw.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	for _, entry := range entries {
		moves, ok := entry.([]any)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		for _, move := range moves {
			if _, ok := move.(float64); !ok {
				return nil, apierr.NewInvalidParam()
			}
		}
	}

	logs, err := json.Marshal(entries)
	if err != nil {
		return nil, apierr.NewInvalidParam()
	}
	return logs, nil
}

// packBubbleGameRecords renders the records of a ranking.
//
// The rules are the ones of the upstream BubbleGameRecord packing: a record
// is its identifier, its score and the account that played it, and the
// account is left out when it is gone.
func packBubbleGameRecords(ctx context.Context, req *api.Request, records []sqlc.BubbleGameRecord) ([]any, error) {
	userIDs := make([]string, 0, len(records))
	seen := make(map[string]bool, len(records))
	for i := range records {
		if !seen[records[i].UserID] {
			seen[records[i].UserID] = true
			userIDs = append(userIDs, records[i].UserID)
		}
	}

	accounts := make([]*sqlc.User, 0, len(userIDs))
	if len(userIDs) > 0 {
		found, err := req.Deps.Users.FindByIDs(ctx, userIDs)
		if err != nil {
			return nil, err
		}
		accounts = found
	}

	packedUsers := make(map[string]any, len(accounts))
	for _, account := range accounts {
		packed, err := req.Deps.Users.Pack(ctx, account, user.PackOptions{Schema: user.SchemaLite})
		if err != nil {
			return nil, err
		}
		packedUsers[account.ID] = packed
	}

	out := make([]any, 0, len(records))
	for i := range records {
		entry := map[string]any{
			"id":    records[i].ID,
			"score": int(records[i].Score),
		}
		if packed, ok := packedUsers[records[i].UserID]; ok {
			entry["user"] = packed
		}
		out = append(out, entry)
	}
	return out, nil
}
