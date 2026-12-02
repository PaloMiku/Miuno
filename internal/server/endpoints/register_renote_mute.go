/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerRenoteMute adds the endpoints of the accounts whose renotes an account mutes.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerRenoteMute(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "renote-mute/create",
		Tags:              []string{"account"},
		AppPermission:     "write:mutes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 20},
		Description:       "Mute the renotes of a user.",
		Handler:           renoteMuteCreate,
	})

	r.Register(api.Spec{
		Name:              "renote-mute/delete",
		Tags:              []string{"account"},
		AppPermission:     "write:mutes",
		RequireCredential: true,
		Description:       "Unmute the renotes of a user.",
		Handler:           renoteMuteDelete,
	})

	r.Register(api.Spec{
		Name:              "renote-mute/list",
		Tags:              []string{"account"},
		AppPermission:     "read:mutes",
		RequireCredential: true,
		Description:       "List of the users whose renotes are muted.",
		Handler:           renoteMuteList,
	})
}
