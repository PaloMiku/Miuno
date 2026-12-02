/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerSw adds the endpoints of the service worker of the client.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerSw(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "sw/register",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Register to receive push notifications.",
		Handler:           swRegister,
	})

	r.Register(api.Spec{
		Name:              "sw/show-registration",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Check push notification registration exists.",
		Handler:           swShowRegistration,
	})

	r.Register(api.Spec{
		Name:        "sw/unregister",
		Tags:        []string{"account"},
		Limit:       &api.Limit{Duration: time.Hour, Max: 30},
		Description: "Unregister from receiving push notifications.",
		Handler:     swUnregister,
	})

	r.Register(api.Spec{
		Name:              "sw/update-registration",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Update push notification registration.",
		Handler:           swUpdateRegistration,
	})
}
