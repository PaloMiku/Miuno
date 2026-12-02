/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerEmailAddress adds the endpoints of the availability of an address.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerEmailAddress(r *api.Registry) {
	r.Register(api.Spec{
		Name:        "email-address/available",
		Tags:        []string{"users"},
		Description: "Tell whether an address of mail is free.",
		Handler:     instanceEmailAvailable,
	})
}
