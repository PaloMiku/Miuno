/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerUsers adds the endpoints of the accounts of the instance.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerUsers(r *api.Registry) {
	r.Register(api.Spec{
		Name:        "users/show",
		Tags:        []string{"users"},
		Description: "Show the properties of a user.",
		Handler:     usersShow,
	})

	r.Register(api.Spec{
		Name:        "users/followers",
		Tags:        []string{"users"},
		Description: "Show everyone that follows this user.",
		Handler:     usersFollowers,
	})

	r.Register(api.Spec{
		Name:        "users/following",
		Tags:        []string{"users"},
		Description: "Show everyone that this user is following.",
		Handler:     usersFollowing,
	})

	r.Register(api.Spec{
		Name:        "users/notes",
		Tags:        []string{"users", "notes"},
		Description: "Show the notes of a user.",
		Handler:     usersNotes,
	})

	r.Register(api.Spec{
		Name:              "users/update-memo",
		Tags:              []string{"account", "users"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Write the personal memo of a user.",
		Handler:           usersUpdateMemo,
	})

	r.Register(api.Spec{
		Name:              "users/relation",
		Tags:              []string{"users"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show the different kinds of relations between the authenticated user and the specified user(s).",
		Handler:           usersRelation,
	})

	r.Register(api.Spec{
		Name:        "users/reactions",
		Tags:        []string{"users", "reactions"},
		Description: "Show all reactions this user made.",
		Handler:     usersReactions,
	})

	r.Register(api.Spec{
		Name:        "users/featured-notes",
		Tags:        []string{"notes"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show the notes of a user that the instance highlights.",
		Handler:     usersFeaturedNotes,
	})

	r.Register(api.Spec{
		Name:               "users/search",
		Tags:               []string{"users"},
		RequiredRolePolicy: "canSearchUsers",
		Description:        "Search for users.",
		Handler:            usersSearch,
	})

	r.Register(api.Spec{
		Name:        "users/search-by-username-and-host",
		Tags:        []string{"users"},
		Description: "Search for a user by username and/or host.",
		Handler:     usersSearchByUsernameAndHost,
	})

	r.Register(api.Spec{
		Name:        "users/achievements",
		Tags:        []string{"users"},
		Description: "Show the achievements of an account.",
		Handler:     usersAchievements,
	})

	r.Register(api.Spec{
		Name:              "users/recommendation",
		Tags:              []string{"users"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show the accounts the caller may be interested in.",
		Handler:           usersRecommendation,
	})

	r.Register(api.Spec{
		Name:              "users/get-following-users-by-birthday",
		Tags:              []string{"users"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show the accounts the caller follows whose birthday falls in the given range.",
		Handler:           usersFollowingByBirthday,
	})

	r.Register(api.Spec{
		Name:        "users/get-frequently-replied-users",
		Tags:        []string{"users"},
		Description: "Show the accounts an account replies to the most.",
		Handler:     usersFrequentlyRepliedUsers,
	})

	r.Register(api.Spec{
		Name:              "users/report-abuse",
		Tags:              []string{"users"},
		AppPermission:     "write:report-abuse",
		RequireCredential: true,
		Description:       "File a report of an account.",
		Handler:           usersReportAbuse,
	})

	r.Register(api.Spec{
		Name:        "users",
		Tags:        []string{"users"},
		Description: "List the accounts of the instance.",
		Handler:     instanceUsers,
	})
}
