/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerFederation adds the endpoints of the instances that the instance federates with.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerFederation(r *api.Registry) {
	r.Register(api.Spec{
		Name:        "federation/followers",
		Tags:        []string{"federation"},
		Description: "Show the followers that live on an instance.",
		Handler:     federationFollowers,
	})

	r.Register(api.Spec{
		Name:        "federation/following",
		Tags:        []string{"federation"},
		Description: "Show the accounts that an instance follows.",
		Handler:     federationFollowing,
	})

	r.Register(api.Spec{
		Name:        "federation/instances",
		Tags:        []string{"federation"},
		AllowGet:    true,
		CacheSec:    3600,
		Limit:       &api.Limit{Duration: 5 * time.Second, Max: 10},
		Description: "Show the instances of the federation.",
		Handler:     federationInstances,
	})

	r.Register(api.Spec{
		Name:        "federation/show-instance",
		Tags:        []string{"federation"},
		Description: "Show one instance of the federation.",
		Handler:     federationShowInstance,
	})

	r.Register(api.Spec{
		Name:        "federation/stats",
		Tags:        []string{"federation"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show the instances of the federation that carry the most of the traffic.",
		Handler:     federationStats,
	})

	r.Register(api.Spec{
		Name:              "federation/update-remote-user",
		Tags:              []string{"federation"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 30},
		Description:       "Read the metadata of a remote account again.",
		Handler:           federationUpdateRemoteUser,
	})

	r.Register(api.Spec{
		Name:        "federation/users",
		Tags:        []string{"federation"},
		Description: "Show the accounts that live on an instance.",
		Handler:     federationUsers,
	})
}
