/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerMeta adds the endpoints of the settings and the statistics of the instance.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerMeta(r *api.Registry) {
	r.Register(api.Spec{
		Name:        "meta",
		Tags:        []string{"meta"},
		Description: "Show the properties of the instance.",
		Handler:     metaEndpoint,
	})

	r.Register(api.Spec{
		Name:        "emojis",
		Tags:        []string{"meta"},
		AllowGet:    true,
		Description: "Show the custom emojis of the instance.",
		Handler:     emojisEndpoint,
	})

	r.Register(api.Spec{
		Name:        "ping",
		Tags:        []string{"meta"},
		Description: "Tell that the instance is there.",
		Handler:     instancePing,
	})

	r.Register(api.Spec{
		Name:        "endpoints",
		Tags:        []string{"meta"},
		Description: "List the endpoints of the instance.",
		Handler:     instanceEndpoints,
	})

	r.Register(api.Spec{
		Name:        "get-online-users-count",
		Tags:        []string{"meta"},
		AllowGet:    true,
		CacheSec:    60,
		Description: "Tell how many accounts are online.",
		Handler:     instanceOnlineUsersCount,
	})

	r.Register(api.Spec{
		Name:        "pinned-users",
		Tags:        []string{"users"},
		Description: "List the accounts the instance pins.",
		Handler:     instancePinnedUsers,
	})

	r.Register(api.Spec{
		Name:        "stats",
		Tags:        []string{"meta"},
		Description: "Tell what the instance holds.",
		Handler:     instanceStats,
	})

	r.Register(api.Spec{
		Name:        "emoji",
		Tags:        []string{"meta"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show a custom emoji of the instance.",
		Handler:     instanceEmoji,
	})

	r.Register(api.Spec{
		Name:        "get-avatar-decorations",
		Tags:        []string{"users"},
		Description: "List the decorations of the avatars of the instance.",
		Handler:     instanceAvatarDecorations,
	})

	r.Register(api.Spec{
		Name:        "retention",
		Tags:        []string{"users"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "List the aggregations of the retention of the instance.",
		Handler:     instanceRetention,
	})

	r.Register(api.Spec{
		Name:        "server-info",
		Tags:        []string{"meta"},
		AllowGet:    true,
		CacheSec:    60,
		Description: "Show the state of the machine the instance runs on.",
		Handler:     serverInfo,
	})

	r.Register(api.Spec{
		Name:        "endpoint",
		Tags:        []string{"meta"},
		Description: "Show the parameters of an endpoint of the instance.",
		Handler:     endpointEndpoint,
	})
}
