/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerMute adds the endpoints of the accounts that an account mutes.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerMute(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "mute/create",
		Tags:              []string{"account"},
		AppPermission:     "write:mutes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 20},
		Description:       "Mute a user.",
		Handler:           muteCreate,
	})

	r.Register(api.Spec{
		Name:              "mute/delete",
		Tags:              []string{"account"},
		AppPermission:     "write:mutes",
		RequireCredential: true,
		Description:       "Unmute a user.",
		Handler:           muteDelete,
	})

	r.Register(api.Spec{
		Name:              "mute/list",
		Tags:              []string{"account"},
		AppPermission:     "read:mutes",
		RequireCredential: true,
		Description:       "List of muted users.",
		Handler:           muteList,
	})
}
