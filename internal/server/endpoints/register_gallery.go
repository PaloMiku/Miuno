/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerGallery adds the endpoints of the gallery posts of an account.
//
// The names, the tags, the permissions and the limits are the ones of the
// upstream endpoints of packages/backend/src/server/api/endpoints/gallery,
// of i/gallery and of users/gallery.
func registerGallery(r *api.Registry) {
	r.Register(api.Spec{
		Name:        "gallery/featured",
		Tags:        []string{"gallery"},
		Description: "List all featured gallery posts.",
		Handler:     galleryFeatured,
	})

	r.Register(api.Spec{
		Name:        "gallery/popular",
		Tags:        []string{"gallery"},
		Description: "List all popular gallery posts.",
		Handler:     galleryPopular,
	})

	r.Register(api.Spec{
		Name:        "gallery/posts",
		Tags:        []string{"gallery"},
		Description: "List all gallery posts.",
		Handler:     galleryPosts,
	})

	r.Register(api.Spec{
		Name:              "gallery/posts/create",
		Tags:              []string{"gallery"},
		AppPermission:     "write:gallery",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 20},
		Description:       "Create a gallery post.",
		Handler:           galleryPostsCreate,
	})

	r.Register(api.Spec{
		Name:              "gallery/posts/delete",
		Tags:              []string{"gallery"},
		AppPermission:     "write:gallery",
		RequireCredential: true,
		Description:       "Delete a gallery post.",
		Handler:           galleryPostsDelete,
	})

	r.Register(api.Spec{
		Name:              "gallery/posts/like",
		Tags:              []string{"gallery"},
		AppPermission:     "write:gallery-likes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Like a gallery post.",
		Handler:           galleryPostsLike,
	})

	r.Register(api.Spec{
		Name:        "gallery/posts/show",
		Tags:        []string{"gallery"},
		Description: "Show the properties of a gallery post.",
		Handler:     galleryPostsShow,
	})

	r.Register(api.Spec{
		Name:              "gallery/posts/unlike",
		Tags:              []string{"gallery"},
		AppPermission:     "write:gallery-likes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Unlike a gallery post.",
		Handler:           galleryPostsUnlike,
	})

	r.Register(api.Spec{
		Name:              "gallery/posts/update",
		Tags:              []string{"gallery"},
		AppPermission:     "write:gallery",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 300},
		Description:       "Update the properties of a gallery post.",
		Handler:           galleryPostsUpdate,
	})

	r.Register(api.Spec{
		Name:              "i/gallery/likes",
		Tags:              []string{"account", "gallery"},
		AppPermission:     "read:gallery-likes",
		RequireCredential: true,
		Description:       "List the gallery posts the authenticated user liked.",
		Handler:           iGalleryLikes,
	})

	r.Register(api.Spec{
		Name:              "i/gallery/posts",
		Tags:              []string{"account", "gallery"},
		AppPermission:     "read:gallery",
		RequireCredential: true,
		Description:       "List the gallery posts of the authenticated user.",
		Handler:           iGalleryPosts,
	})

	r.Register(api.Spec{
		Name:        "users/gallery/posts",
		Tags:        []string{"users", "gallery"},
		Description: "Show all gallery posts by the given user.",
		Handler:     usersGalleryPosts,
	})
}
