/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerFollowing adds the endpoints of the accounts that an account follows.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerFollowing(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "following/create",
		Tags:              []string{"following", "users"},
		AppPermission:     "write:following",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 100},
		Description:       "Follow a user.",
		Handler:           followingCreate,
	})

	r.Register(api.Spec{
		Name:              "following/delete",
		Tags:              []string{"following", "users"},
		AppPermission:     "write:following",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 100},
		Description:       "Unfollow a user.",
		Handler:           followingDelete,
	})

	r.Register(api.Spec{
		Name:              "following/update",
		Tags:              []string{"following", "users"},
		AppPermission:     "write:following",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 100},
		Description:       "Change the settings of a follow.",
		Handler:           followingUpdate,
	})

	r.Register(api.Spec{
		Name:              "following/update-all",
		Tags:              []string{"following", "users"},
		AppPermission:     "write:following",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 10},
		Description:       "Change the settings of every follow.",
		Handler:           followingUpdateAll,
	})

	r.Register(api.Spec{
		Name:              "following/invalidate",
		Tags:              []string{"following", "users"},
		AppPermission:     "write:following",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 100},
		Description:       "Remove a follower.",
		Handler:           followingInvalidate,
	})

	r.Register(api.Spec{
		Name:              "following/list",
		Tags:              []string{"users"},
		AppPermission:     "read:following",
		RequireCredential: true,
		Description:       "List of following users",
		Handler:           followingList,
	})

	r.Register(api.Spec{
		Name:              "following/requests/list",
		Tags:              []string{"following", "account"},
		AppPermission:     "read:following",
		RequireCredential: true,
		Description:       "List of received follow requests.",
		Handler:           followingRequestsList,
	})

	r.Register(api.Spec{
		Name:              "following/requests/sent",
		Tags:              []string{"following", "account"},
		AppPermission:     "read:following",
		RequireCredential: true,
		Description:       "List of sent follow requests.",
		Handler:           followingRequestsSent,
	})

	r.Register(api.Spec{
		Name:              "following/requests/accept",
		Tags:              []string{"following", "account"},
		AppPermission:     "write:following",
		RequireCredential: true,
		Description:       "Accept a follow request.",
		Handler:           followingRequestsAccept,
	})

	r.Register(api.Spec{
		Name:              "following/requests/reject",
		Tags:              []string{"following", "account"},
		AppPermission:     "write:following",
		RequireCredential: true,
		Description:       "Reject a follow request.",
		Handler:           followingRequestsReject,
	})

	r.Register(api.Spec{
		Name:              "following/requests/cancel",
		Tags:              []string{"following", "account"},
		AppPermission:     "write:following",
		RequireCredential: true,
		Description:       "Cancel a sent follow request.",
		Handler:           followingRequestsCancel,
	})
}
