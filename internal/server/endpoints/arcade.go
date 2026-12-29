/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"time"

	"github.com/PaloMiku/miuno/internal/core/arcade"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

func registerArcade(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "miuno/lantern/start",
		Tags:              []string{"arcade"},
		RequireCredential: true,
		AppPermission:     "write:account",
		Description:       "Issue a round with its initial board, deterministic piece sequence and reward ticket.",
		Response: api.JSON(api.Object(map[string]api.Schema{
			"day": api.String(), "seed": api.Integer(), "cells": api.ArrayOf(api.Integer()),
			"shapes": api.ArrayOf(api.String()), "ticket": api.String(), "owned": api.Boolean(),
		}, "day", "seed", "cells", "shapes", "ticket", "owned")),
		Handler: func(ctx context.Context, req *api.Request) (any, error) {
			me, err := requireUser(ctx, req)
			if err != nil {
				return nil, err
			}
			now := time.Now()
			mode, _ := req.Params.String("mode")
			round, err := req.Deps.Arcade.StartLantern(ctx, me.ID, mode, now)
			if errors.Is(err, arcade.ErrInvalid) {
				return nil, apierr.NewInvalidParam()
			}
			return round, err
		},
	})
	r.Register(api.Spec{
		Name:              "miuno/lantern/finish",
		Tags:              []string{"arcade"},
		RequireCredential: true,
		AppPermission:     "write:account",
		Description:       "Verify a finished round, save its score and unlock the 2027 lantern avatar frame.",
		Response:          api.JSON(api.Object(map[string]api.Schema{"owned": api.Boolean()}, "owned")),
		Handler: func(ctx context.Context, req *api.Request) (any, error) {
			me, err := requireUser(ctx, req)
			if err != nil {
				return nil, err
			}
			ticket, _ := req.Params.String("ticket")
			moves, _ := req.Params.String("moves")
			err = req.Deps.Arcade.FinishLantern(ctx, me.ID, ticket, moves)
			if errors.Is(err, arcade.ErrInvalid) {
				return nil, apierr.NewInvalidParam()
			}
			if err != nil {
				return nil, err
			}
			return map[string]bool{"owned": true}, nil
		},
	})

	r.Register(api.Spec{
		Name:        "miuno/lantern/ranking",
		Tags:        []string{"arcade"},
		AllowGet:    true,
		Description: "Top twenty lantern players by best score.",
		Response: api.JSON(api.ArrayOf(api.Object(map[string]api.Schema{
			"username": api.String(),
			"user":     api.Ref("UserLite"),
			"best":     api.Integer(),
		}, "username", "best"))),
		Handler: func(ctx context.Context, req *api.Request) (any, error) {
			entries, err := req.Deps.Arcade.LanternRanking(ctx)
			if err != nil {
				return nil, err
			}
			ids := make([]string, len(entries))
			for i, entry := range entries {
				ids[i] = entry.UserID
			}
			users, err := packRankingUsers(ctx, req, ids)
			if err != nil {
				return nil, err
			}
			type record struct {
				arcade.Entry
				User any `json:"user,omitempty"`
			}
			result := make([]record, len(entries))
			for i, entry := range entries {
				result[i] = record{Entry: entry, User: users[entry.UserID]}
			}
			return result, nil
		},
	})

	r.Register(api.Spec{
		Name:              "miuno/arcade/play",
		Tags:              []string{"arcade"},
		RequireCredential: true,
		AppPermission:     "write:account",
		Limit:             &api.Limit{Duration: time.Minute, Max: 600},
		Description:       "Resume, start or move. Use directions left/up/right/down (0–3), or zero-based cell indices. Add 81 to toggle a flag. Tower uses a drop position (0–160) and returns the last eight stable positions in cells.",
		Response: api.JSON(api.Object(map[string]api.Schema{
			"cells":    api.ArrayOf(api.Integer()),
			"revision": api.Integer(),
			"status":   api.String(),
			"best":     api.Integer(),
			"score":    api.Integer(),
			"mismatch": api.ArrayOf(api.Integer()),
			"elapsed":  api.Integer(),
		}, "cells", "revision", "status", "score", "best", "mismatch", "elapsed")),
		Handler: arcadePlay,
	})
	r.Register(api.Spec{
		Name:        "miuno/arcade/ranking",
		Tags:        []string{"arcade"},
		AllowGet:    true,
		Description: "Top ten players by height, points, completion milliseconds or pair attempts.",
		Response: api.JSON(api.ArrayOf(api.Object(map[string]api.Schema{
			"username": api.String(),
			"user":     api.Ref("UserLite"),
			"best":     api.Integer(),
		}, "username", "best"))),
		Handler: func(ctx context.Context, req *api.Request) (any, error) {
			game, _ := req.Params.String("game")
			entries, err := req.Deps.Arcade.Ranking(ctx, game)
			if err != nil {
				return nil, err
			}
			ids := make([]string, len(entries))
			for i, entry := range entries {
				ids[i] = entry.UserID
			}
			users, err := packRankingUsers(ctx, req, ids)
			if err != nil {
				return nil, err
			}
			type record struct {
				arcade.Entry
				User any `json:"user,omitempty"`
			}
			result := make([]record, len(entries))
			for i, entry := range entries {
				result[i] = record{Entry: entry, User: users[entry.UserID]}
			}
			return result, nil
		},
	})
}

func arcadePlay(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	game, _ := req.Params.String("game")
	command, _ := req.Params.String("command")
	revision, hasRevision := req.Params.Int("revision")
	action, hasAction := req.Params.Int("action")
	if (command != "resume" && (!hasRevision || revision > 1<<31-1)) || (command == "move" && !hasAction) {
		return nil, apierr.NewInvalidParam()
	}
	view, err := req.Deps.Arcade.Play(ctx, me.ID, game, command, revision, action)
	if errors.Is(err, arcade.ErrInvalid) {
		return nil, apierr.NewInvalidParam()
	}
	return view, err
}

func packRankingUsers(ctx context.Context, req *api.Request, userIDs []string) (map[string]any, error) {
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

	return packedUsers, nil
}
