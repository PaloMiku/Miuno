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
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

func registerArcade(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "miuno/arcade/play",
		Tags:              []string{"arcade"},
		RequireCredential: true,
		AppPermission:     "write:account",
		Limit:             &api.Limit{Duration: time.Minute, Max: 600},
		Description:       "Resume, start or move. Use directions left/up/right/down (0–3), or zero-based cell indices. Add 81 to toggle a flag.",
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
		Description: "Top ten players by points, completion milliseconds or pair attempts.",
		Response: api.JSON(api.ArrayOf(api.Object(map[string]api.Schema{
			"username": api.String(),
			"best":     api.Integer(),
		}, "username", "best"))),
		Handler: func(ctx context.Context, req *api.Request) (any, error) {
			game, _ := req.Params.String("game")
			return req.Deps.Arcade.Ranking(ctx, game)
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
