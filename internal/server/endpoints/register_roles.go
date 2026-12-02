/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerRoles adds the endpoints of the roles of the instance.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerRoles(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "roles/list",
		Tags:              []string{"role"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "List the roles of the instance.",
		Handler:           rolesList,
	})

	r.Register(api.Spec{
		Name:        "roles/show",
		Tags:        []string{"role", "users"},
		Description: "Show a role.",
		Handler:     rolesShow,
	})

	r.Register(api.Spec{
		Name:        "roles/users",
		Tags:        []string{"role", "users"},
		Description: "Show the users that hold a role.",
		Handler:     rolesUsers,
	})

	r.Register(api.Spec{
		Name:              "roles/notes",
		Tags:              []string{"role", "notes"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "List the notes of a role.",
		Handler:           rolesNotes,
	})
}
