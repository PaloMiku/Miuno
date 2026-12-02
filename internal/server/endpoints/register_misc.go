/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerMisc adds the endpoints of the endpoints of the instance that belong to no domain of the API.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerMisc(r *api.Registry) {
	r.Register(api.Spec{
		Name:        "test",
		Tags:        []string{"non-productive"},
		Description: "Echo the parameters of the call.",
		Handler:     instanceTest,
	})

	r.Register(api.Spec{
		Name:              "fetch-external-resources",
		Tags:              []string{"meta"},
		RequireCredential: true,
		Secure:            true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 50},
		Description:       "Read a resource of another address.",
		Handler:           fetchExternalResources,
	})

	r.Register(api.Spec{
		Name:        "fetch-rss",
		Tags:        []string{"meta"},
		AllowGet:    true,
		CacheSec:    180,
		Limit:       &api.Limit{Duration: time.Minute, Max: 300},
		Description: "Read the feed of an address.",
		Handler:     fetchRSS,
	})
}
