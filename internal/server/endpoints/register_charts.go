/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerCharts adds the endpoints of the charts of the instance.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerCharts(r *api.Registry) {
	r.Register(api.Spec{
		Name:        "charts/active-users",
		Tags:        []string{"charts", "users"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show the accounts that read or wrote a note.",
		Handler:     chartsActiveUsers,
	})

	r.Register(api.Spec{
		Name:        "charts/drive",
		Tags:        []string{"charts", "drive"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show the files of the drive.",
		Handler:     chartsDrive,
	})

	r.Register(api.Spec{
		Name:        "charts/notes",
		Tags:        []string{"charts", "notes"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show the notes of the instance.",
		Handler:     chartsNotes,
	})

	r.Register(api.Spec{
		Name:        "charts/users",
		Tags:        []string{"charts", "users"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show the accounts of the instance.",
		Handler:     chartsUsers,
	})

	r.Register(api.Spec{
		Name:        "charts/user/drive",
		Tags:        []string{"charts", "drive", "users"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show the files of the drive of an account.",
		Handler:     chartsUserDrive,
	})

	r.Register(api.Spec{
		Name:        "charts/user/following",
		Tags:        []string{"charts", "users", "following"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show the follows of an account.",
		Handler:     chartsUserFollowing,
	})

	r.Register(api.Spec{
		Name:        "charts/user/notes",
		Tags:        []string{"charts", "users", "notes"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show the notes of an account.",
		Handler:     chartsUserNotes,
	})

	r.Register(api.Spec{
		Name:        "charts/user/pv",
		Tags:        []string{"charts", "users"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show the visits of the profile of an account.",
		Handler:     chartsUserPv,
	})

	r.Register(api.Spec{
		Name:        "charts/user/reactions",
		Tags:        []string{"charts", "users", "reactions"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show the reactions that the notes of an account received.",
		Handler:     chartsUserReactions,
	})

	// The charts of the federation.
	r.Register(api.Spec{
		Name:        "charts/ap-request",
		Tags:        []string{"charts"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show the requests of the federation.",
		Handler:     chartsAPRequest,
	})

	r.Register(api.Spec{
		Name:        "charts/federation",
		Tags:        []string{"charts"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show the traffic of the federation.",
		Handler:     chartsFederation,
	})

	r.Register(api.Spec{
		Name:        "charts/instance",
		Tags:        []string{"charts"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show the traffic of one instance of the federation.",
		Handler:     chartsInstance,
	})
}
