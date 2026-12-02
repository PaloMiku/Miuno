/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerFlash adds the endpoints of the Plays of an account.
//
// The names, the tags, the permissions and the limits are the ones of the
// upstream endpoints of packages/backend/src/server/api/endpoints/flash and
// of users/flashs.
func registerFlash(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "flash/create",
		Tags:              []string{"flash"},
		AppPermission:     "write:flash",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 10},
		Description:       "Create a flash.",
		Handler:           flashesCreate,
	})

	r.Register(api.Spec{
		Name:              "flash/delete",
		Tags:              []string{"flashs"},
		AppPermission:     "write:flash",
		RequireCredential: true,
		Description:       "Delete a flash.",
		Handler:           flashesDelete,
	})

	r.Register(api.Spec{
		Name:        "flash/featured",
		Tags:        []string{"flash"},
		Description: "List all featured flashs.",
		Handler:     flashesFeatured,
	})

	r.Register(api.Spec{
		Name:              "flash/like",
		Tags:              []string{"flash"},
		AppPermission:     "write:flash-likes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Like a flash.",
		Handler:           flashesLike,
	})

	r.Register(api.Spec{
		Name:              "flash/my",
		Tags:              []string{"account", "flash"},
		AppPermission:     "read:flash",
		RequireCredential: true,
		Description:       "List the flashs of the authenticated user.",
		Handler:           flashesMy,
	})

	r.Register(api.Spec{
		Name:              "flash/my-likes",
		Tags:              []string{"account", "flash"},
		AppPermission:     "read:flash-likes",
		RequireCredential: true,
		Description:       "List the flashs the authenticated user liked.",
		Handler:           flashesMyLikes,
	})

	r.Register(api.Spec{
		Name:        "flash/search",
		Tags:        []string{"flash"},
		Description: "Search for a flash.",
		Handler:     flashesSearch,
	})

	r.Register(api.Spec{
		Name:        "flash/show",
		Tags:        []string{"flashs"},
		Description: "Show the properties of a flash.",
		Handler:     flashesShow,
	})

	r.Register(api.Spec{
		Name:              "flash/unlike",
		Tags:              []string{"flash"},
		AppPermission:     "write:flash-likes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Unlike a flash.",
		Handler:           flashesUnlike,
	})

	r.Register(api.Spec{
		Name:              "flash/update",
		Tags:              []string{"flash"},
		AppPermission:     "write:flash",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 300},
		Description:       "Update the properties of a flash.",
		Handler:           flashesUpdate,
	})

	r.Register(api.Spec{
		Name:        "users/flashs",
		Tags:        []string{"users", "flashs"},
		Description: "Show all flashs this user created.",
		Handler:     usersFlashes,
	})
}
