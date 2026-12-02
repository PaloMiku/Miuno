/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerAuth adds the endpoints of the routes of the sign in, the sign up and the addresses of an account.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerAuth(r *api.Registry) {
	r.Register(api.Spec{
		Name:        "signup",
		Tags:        []string{"auth"},
		Description: "Create an account.",
		Handler:     signup,
		// The upstream backend serves the sign ups outside of the registry of
		// its endpoints and holds no limit on them; the sign ups of the port
		// are a route of the registry, and an instance with the sign ups open
		// is an instance a script can fill with accounts unless the route
		// costs something.
		Limit: &api.Limit{Duration: time.Hour, Max: 10},
	})

	r.Register(api.Spec{
		Name:        "signin-flow",
		Tags:        []string{"auth"},
		Description: "Sign in to the instance.",
		Handler:     signinFlow,
	})

	r.Register(api.Spec{
		Name:        "signin-with-passkey",
		Tags:        []string{"auth"},
		Description: "Sign in to the instance with a passkey.",
		Handler:     signinWithPasskey,
	})

	r.Register(api.Spec{
		Name:        "auth/session/generate",
		Tags:        []string{"auth"},
		Description: "Draw a session of the authorization of an application.",
		Handler:     authSessionGenerate,
	})

	r.Register(api.Spec{
		Name:        "auth/session/show",
		Tags:        []string{"auth"},
		Description: "Show a session of the authorization of an application.",
		Handler:     authSessionShow,
	})

	r.Register(api.Spec{
		Name:        "auth/session/userkey",
		Tags:        []string{"auth"},
		Description: "Hand the access token of an application to the application.",
		Handler:     authSessionUserKey,
	})

	r.Register(api.Spec{
		Name:              "auth/accept",
		Tags:              []string{"auth"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Authorize the account for an application.",
		Handler:           authAccept,
	})

	r.Register(api.Spec{
		Name:        "request-reset-password",
		Tags:        []string{"reset password"},
		Limit:       &api.Limit{Duration: time.Hour, Max: 3},
		Description: "Request a users password to be reset.",
		Handler:     requestResetPassword,
	})

	r.Register(api.Spec{
		Name:        "reset-password",
		Tags:        []string{"reset password"},
		Description: "Complete the password reset that was previously requested.",
		Handler:     resetPassword,
	})

	r.Register(api.Spec{
		Name:        "verify-email",
		Tags:        []string{"account"},
		Description: "Verify the address of the mail of the account.",
		Handler:     verifyEmail,
	})

	r.Register(api.Spec{
		Name:        "signup-pending",
		Tags:        []string{"auth"},
		Description: "Complete the signup that was previously requested.",
		Handler:     signupPending,
	})

	r.Register(api.Spec{
		Name:        "reset-db",
		Tags:        []string{"non-productive"},
		Description: "Only available when running with <code>NODE_ENV=testing</code>. Reset the database and flush Redis.",
		Handler:     resetDB,
	})
}
