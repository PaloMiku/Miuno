/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerBubbleGame adds the endpoints of the bubble game.
//
// The names, the permissions and the limits are the ones of the upstream
// endpoints of packages/backend/src/server/api/endpoints/bubble-game.
func registerBubbleGame(r *api.Registry) {
	r.Register(api.Spec{
		Name:        "bubble-game/ranking",
		Tags:        []string{"bubble-game"},
		AllowGet:    true,
		CacheSec:    60,
		Description: "List the best records of a game mode.",
		Handler:     bubbleGameRanking,
	})

	r.Register(api.Spec{
		Name:              "bubble-game/register",
		Tags:              []string{"bubble-game"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 120},
		Description:       "Register a record of the bubble game.",
		Handler:           bubbleGameRegister,
	})
}
