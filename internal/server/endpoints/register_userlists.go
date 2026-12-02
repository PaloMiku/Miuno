/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerUserLists adds the endpoints of the lists of accounts an account
// keeps.
//
// The names, the tags, the permissions and the limits are the ones of the
// upstream endpoints of packages/backend/src/server/api/endpoints/users/lists.
func registerUserLists(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "users/lists/create",
		Tags:              []string{"lists"},
		AppPermission:     "write:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Create a new list of users.",
		Handler:           userListsCreate,
	})

	r.Register(api.Spec{
		Name:              "users/lists/create-from-public",
		AppPermission:     "write:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Create a new list of users out of a public list.",
		Handler:           userListsCreateFromPublic,
	})

	r.Register(api.Spec{
		Name:              "users/lists/delete",
		Tags:              []string{"lists"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Delete an existing list of users.",
		Handler:           userListsDelete,
	})

	r.Register(api.Spec{
		Name:              "users/lists/favorite",
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Mark a public list as a favorite.",
		Handler:           userListsFavorite,
	})

	r.Register(api.Spec{
		Name:              "users/lists/get-memberships",
		Tags:              []string{"lists", "account"},
		AppPermission:     "read:account",
		RequireCredential: false,
		Description:       "List of the members of a list.",
		Handler:           userListsGetMemberships,
	})

	r.Register(api.Spec{
		Name:              "users/lists/list",
		Tags:              []string{"lists", "account"},
		AppPermission:     "read:account",
		RequireCredential: false,
		Description:       "Show all lists that the authenticated user has created.",
		Handler:           userListsList,
	})

	r.Register(api.Spec{
		Name:              "users/lists/pull",
		Tags:              []string{"lists", "users"},
		AppPermission:     "write:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Remove a user from a list.",
		Handler:           userListsPull,
	})

	r.Register(api.Spec{
		Name:              "users/lists/push",
		Tags:              []string{"lists", "users"},
		AppPermission:     "write:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 30},
		Description:       "Add a user to an existing list.",
		Handler:           userListsPush,
	})

	r.Register(api.Spec{
		Name:              "users/lists/show",
		Tags:              []string{"lists", "account"},
		AppPermission:     "read:account",
		RequireCredential: false,
		Description:       "Show the properties of a list.",
		Handler:           userListsShow,
	})

	r.Register(api.Spec{
		Name:              "users/lists/unfavorite",
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Take the mark of a favorite off a public list.",
		Handler:           userListsUnfavorite,
	})

	r.Register(api.Spec{
		Name:              "users/lists/update",
		Tags:              []string{"lists"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Update the properties of a list.",
		Handler:           userListsUpdate,
	})

	r.Register(api.Spec{
		Name:              "users/lists/update-membership",
		Tags:              []string{"lists", "users"},
		AppPermission:     "write:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Update whether the replies of a member are in the list.",
		Handler:           userListsUpdateMembership,
	})
}
