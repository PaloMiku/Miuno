/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerAp adds the endpoints of the ActivityPub objects that the instance fetches for a caller.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerAp(r *api.Registry) {
	// The endpoints of the federation.
	//
	// The upstream backend serves them for the other instances of the
	// network, and the port serves them the same way.
	//
	// The registration carries the fields of the upstream `meta` export, so
	// that the contract with the upstream backend can be checked field by
	// field instead of by reading the two sides side by side.
	//
	// Source: packages/backend/src/server/api/endpoint-list.ts
	r.Register(api.Spec{
		Name:              "ap/get",
		Tags:              []string{"federation"},
		AppPermission:     "read:federation",
		RequireCredential: true,
		RequireAdmin:      true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 30},
		Description:       "Read the document of an object of the federation.",
		Handler:           apGet,
	})

	r.Register(api.Spec{
		Name:              "ap/show",
		Tags:              []string{"federation"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 30},
		Description:       "Show the account or the note that an address of the federation names.",
		Handler:           apShow,
	})
}
