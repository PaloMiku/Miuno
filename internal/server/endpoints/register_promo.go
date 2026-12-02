/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerPromo adds the endpoints of the promotion of the instance.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerPromo(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "promo/read",
		Tags:              []string{"notes"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Tell that the caller has read the note of a promotion.",
		Handler:           instancePromoRead,
	})
}
