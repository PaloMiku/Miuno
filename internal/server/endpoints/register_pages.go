/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerPages adds the endpoints of the pages of an account and the events
// a page sends to its author.
//
// The names, the tags, the permissions and the limits are the ones of the
// upstream endpoints of packages/backend/src/server/api/endpoints/pages, of
// page-push, of i/pages, of i/page-likes and of users/pages.
func registerPages(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "pages/create",
		Tags:              []string{"pages"},
		AppPermission:     "write:pages",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 10},
		Description:       "Create a page.",
		Handler:           pagesCreate,
	})

	r.Register(api.Spec{
		Name:              "pages/delete",
		Tags:              []string{"pages"},
		AppPermission:     "write:pages",
		RequireCredential: true,
		Description:       "Delete a page.",
		Handler:           pagesDelete,
	})

	r.Register(api.Spec{
		Name:        "pages/featured",
		Tags:        []string{"pages"},
		Description: "List the pages that were liked the most.",
		Handler:     pagesFeatured,
	})

	r.Register(api.Spec{
		Name:              "pages/like",
		Tags:              []string{"pages"},
		AppPermission:     "write:page-likes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Like a page.",
		Handler:           pagesLike,
	})

	r.Register(api.Spec{
		Name:        "pages/show",
		Tags:        []string{"pages"},
		Description: "Show the properties of a page.",
		Handler:     pagesShow,
	})

	r.Register(api.Spec{
		Name:              "pages/unlike",
		Tags:              []string{"pages"},
		AppPermission:     "write:page-likes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Unlike a page.",
		Handler:           pagesUnlike,
	})

	r.Register(api.Spec{
		Name:              "pages/update",
		Tags:              []string{"pages"},
		AppPermission:     "write:pages",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 300},
		Description:       "Update the properties of a page.",
		Handler:           pagesUpdate,
	})

	r.Register(api.Spec{
		Name:              "i/pages",
		Tags:              []string{"account", "pages"},
		AppPermission:     "read:pages",
		RequireCredential: true,
		Description:       "List the pages of the authenticated user.",
		Handler:           iPages,
	})

	r.Register(api.Spec{
		Name:              "i/page-likes",
		Tags:              []string{"account", "pages"},
		AppPermission:     "read:page-likes",
		RequireCredential: true,
		Description:       "List the pages the authenticated user liked.",
		Handler:           iPageLikes,
	})

	r.Register(api.Spec{
		Name:        "users/pages",
		Tags:        []string{"users", "pages"},
		Description: "Show all pages this user created.",
		Handler:     usersPages,
	})

	r.Register(api.Spec{
		Name:              "page-push",
		RequireCredential: true,
		Secure:            true,
		Description:       "Push an event of a page to its author.",
		Handler:           pagePush,
	})
}
