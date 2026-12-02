/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerOAuth adds the endpoints of the sign in of a service.
//
// The endpoints live in the namespace of the port: the upstream backend has
// no sign in of a service to be compatible with.
func registerOAuth(r *api.Registry) {
	r.Register(api.Spec{
		Name:        "miuno/oauth/url",
		Tags:        []string{"account"},
		Description: "Write the address of the service an account signs in with or binds itself to.",
		Handler:     oauthURL,
	})

	r.Register(api.Spec{
		Name:              "miuno/oauth/bindings",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Show the marks of the services the caller holds.",
		Handler:           oauthBindings,
	})

	r.Register(api.Spec{
		Name:              "miuno/oauth/unbind",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Take a mark of a service away from the caller.",
		Handler:           oauthUnbind,
	})
}
