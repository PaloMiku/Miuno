/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerAntennas adds the endpoints of the antennas of an account.
//
// The names, the tags, the permissions and the limits are the ones of the
// upstream endpoints of packages/backend/src/server/api/endpoints/antennas, of
// i/export-antennas and of i/import-antennas.
func registerAntennas(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "antennas/create",
		Tags:              []string{"antennas"},
		AppPermission:     "write:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Create an antenna.",
		Handler:           antennasCreate,
	})

	r.Register(api.Spec{
		Name:              "antennas/delete",
		Tags:              []string{"antennas"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Delete an antenna.",
		Handler:           antennasDelete,
	})

	r.Register(api.Spec{
		Name:              "antennas/list",
		Tags:              []string{"antennas", "account"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "List the antennas of the authenticated user.",
		Handler:           antennasList,
	})

	r.Register(api.Spec{
		Name:              "antennas/show",
		Tags:              []string{"antennas", "account"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show the properties of an antenna.",
		Handler:           antennasShow,
	})

	r.Register(api.Spec{
		Name:              "antennas/update",
		Tags:              []string{"antennas"},
		AppPermission:     "write:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Update the properties of an antenna.",
		Handler:           antennasUpdate,
	})

	r.Register(api.Spec{
		Name:              "antennas/notes",
		Tags:              []string{"antennas", "account", "notes"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "List the notes of an antenna.",
		Handler:           antennasNotes,
	})

	r.Register(api.Spec{
		Name:              "antennas/remove-note",
		Tags:              []string{"antennas", "account", "notes"},
		AppPermission:     "write:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Remove a note from an antenna.",
		Handler:           antennasRemoveNote,
	})

	r.Register(api.Spec{
		Name:              "i/export-antennas",
		RequireCredential: true,
		Secure:            true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 1},
		Description:       "Export the antennas of the authenticated user.",
		Handler:           iExportAntennas,
	})

	r.Register(api.Spec{
		Name:               "i/import-antennas",
		RequireCredential:  true,
		Secure:             true,
		ProhibitMoved:      true,
		RequiredRolePolicy: "canImportAntennas",
		Limit:              &api.Limit{Duration: time.Hour, Max: 1},
		Description:        "Import the antennas of the authenticated user.",
		Handler:            iImportAntennas,
	})
}
