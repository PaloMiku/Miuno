/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerHashtags adds the endpoints of the hashtags of the instance.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerHashtags(r *api.Registry) {
	r.Register(api.Spec{
		Name:        "hashtags/list",
		Tags:        []string{"hashtags"},
		Description: "List the hashtags of the instance.",
		Handler:     hashtagsList,
	})

	r.Register(api.Spec{
		Name:        "hashtags/search",
		Tags:        []string{"hashtags"},
		Description: "Search the hashtags of the instance.",
		Handler:     hashtagsSearch,
	})

	r.Register(api.Spec{
		Name:        "hashtags/show",
		Tags:        []string{"hashtags"},
		Description: "Show a hashtag.",
		Handler:     hashtagsShow,
	})

	r.Register(api.Spec{
		Name:        "hashtags/trend",
		Tags:        []string{"hashtags"},
		AllowGet:    true,
		CacheSec:    60,
		Description: "Show the hashtags the instance talks about.",
		Handler:     hashtagsTrend,
	})

	r.Register(api.Spec{
		Name:        "hashtags/users",
		Tags:        []string{"hashtags", "users"},
		Description: "Show the users that hold a hashtag.",
		Handler:     hashtagsUsers,
	})
}
