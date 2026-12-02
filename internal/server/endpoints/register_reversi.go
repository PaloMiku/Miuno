/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerReversi adds the endpoints of the games of reversi.
//
// The names, the permissions and the answers are the ones of the upstream
// endpoints of packages/backend/src/server/api/endpoints/reversi.
func registerReversi(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "reversi/cancel-match",
		Tags:              []string{"reversi"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Cancel the invitation to play reversi.",
		Handler:           reversiCancelMatch,
	})

	r.Register(api.Spec{
		Name:        "reversi/games",
		Tags:        []string{"reversi"},
		Description: "List the games of reversi.",
		Handler:     reversiGames,
	})

	r.Register(api.Spec{
		Name:              "reversi/invitations",
		Tags:              []string{"reversi"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "List the accounts that invited the caller to play.",
		Handler:           reversiInvitations,
	})

	r.Register(api.Spec{
		Name:              "reversi/match",
		Tags:              []string{"reversi"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Match the caller with an account or with anybody.",
		Handler:           reversiMatch,
	})

	r.Register(api.Spec{
		Name:        "reversi/show-game",
		Tags:        []string{"reversi"},
		Description: "Show one game of reversi.",
		Handler:     reversiShowGame,
	})

	r.Register(api.Spec{
		Name:              "reversi/surrender",
		Tags:              []string{"reversi"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Surrender a game of reversi.",
		Handler:           reversiSurrender,
	})

	r.Register(api.Spec{
		Name:        "reversi/verify",
		Tags:        []string{"reversi"},
		Description: "Check the checksum of a game of reversi.",
		Handler:     reversiVerify,
	})
}
