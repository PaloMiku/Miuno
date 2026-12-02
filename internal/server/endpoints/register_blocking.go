/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerBlocking adds the endpoints of the accounts that an account blocks.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerBlocking(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "blocking/create",
		Tags:              []string{"account"},
		AppPermission:     "write:blocks",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 20},
		Description:       "Block a user.",
		Handler:           blockingCreate,
	})

	r.Register(api.Spec{
		Name:              "blocking/delete",
		Tags:              []string{"account"},
		AppPermission:     "write:blocks",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 100},
		Description:       "Unblock a user.",
		Handler:           blockingDelete,
	})

	r.Register(api.Spec{
		Name:              "blocking/list",
		Tags:              []string{"account"},
		AppPermission:     "read:blocks",
		RequireCredential: true,
		Description:       "List of blocked users.",
		Handler:           blockingList,
	})
}
