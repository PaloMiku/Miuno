/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerMy adds the endpoints of the reactions of an account to the notes of the instance.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerMy(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "my/apps",
		Tags:              []string{"account", "app"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "List the applications of the account of the caller.",
		Handler:           instanceMyApps,
	})
}
