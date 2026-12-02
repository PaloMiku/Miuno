/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerClips adds the endpoints of the clips of an account.
//
// The names, the tags, the permissions and the limits are the ones of the
// upstream endpoints of packages/backend/src/server/api/endpoints/clips, of
// notes/clips and of users/clips.
func registerClips(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "clips/create",
		Tags:              []string{"clips"},
		AppPermission:     "write:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Create a clip.",
		Handler:           clipsCreate,
	})

	r.Register(api.Spec{
		Name:              "clips/delete",
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Delete a clip.",
		Handler:           clipsDelete,
	})

	r.Register(api.Spec{
		Name:              "clips/list",
		Tags:              []string{"clips", "account"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "List the clips of the authenticated user.",
		Handler:           clipsList,
	})

	r.Register(api.Spec{
		Name:          "clips/show",
		Tags:          []string{"clips", "account"},
		AppPermission: "read:account",
		Description:   "Show the properties of a clip.",
		Handler:       clipsShow,
	})

	r.Register(api.Spec{
		Name:              "clips/update",
		Tags:              []string{"clips"},
		AppPermission:     "write:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Update the properties of a clip.",
		Handler:           clipsUpdate,
	})

	r.Register(api.Spec{
		Name:          "clips/notes",
		Tags:          []string{"account", "notes", "clips"},
		AppPermission: "read:account",
		Description:   "List the notes of a clip.",
		Handler:       clipsNotes,
	})

	r.Register(api.Spec{
		Name:              "clips/add-note",
		Tags:              []string{"account", "notes", "clips"},
		AppPermission:     "write:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 20},
		Description:       "Add a note to a clip.",
		Handler:           clipsAddNote,
	})

	r.Register(api.Spec{
		Name:              "clips/remove-note",
		Tags:              []string{"account", "notes", "clips"},
		AppPermission:     "write:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Remove a note from a clip.",
		Handler:           clipsRemoveNote,
	})

	r.Register(api.Spec{
		Name:              "clips/favorite",
		Tags:              []string{"clip"},
		AppPermission:     "write:clip-favorite",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Mark a clip as a favorite.",
		Handler:           clipsFavorite,
	})

	r.Register(api.Spec{
		Name:              "clips/unfavorite",
		Tags:              []string{"clip"},
		AppPermission:     "write:clip-favorite",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Take the mark of a favorite off a clip.",
		Handler:           clipsUnfavorite,
	})

	r.Register(api.Spec{
		Name:              "clips/my-favorites",
		Tags:              []string{"account", "clip"},
		AppPermission:     "read:clip-favorite",
		RequireCredential: true,
		Description:       "List the clips the authenticated user marked as favorites.",
		Handler:           clipsMyFavorites,
	})

	r.Register(api.Spec{
		Name:          "notes/clips",
		Tags:          []string{"clips", "notes"},
		AppPermission: "read:account",
		Description:   "List the public clips that hold a note.",
		Handler:       notesClips,
	})

	r.Register(api.Spec{
		Name:        "users/clips",
		Tags:        []string{"users", "clips"},
		Description: "Show all clips this user owns.",
		Handler:     usersClips,
	})
}
