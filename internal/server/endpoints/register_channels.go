/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerChannels adds the endpoints of the channels of the instance.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerChannels(r *api.Registry) {
	r.Register(api.Spec{
		Name:               "channels/create",
		Tags:               []string{"channels"},
		AppPermission:      "write:channels",
		RequireCredential:  true,
		ProhibitMoved:      true,
		RequiredRolePolicy: "canCreateChannel",
		Limit:              &api.Limit{Duration: time.Hour, Max: 10},
		Description:        "Create a channel.",
		Handler:            channelsCreate,
	})

	r.Register(api.Spec{
		Name:        "channels/show",
		Tags:        []string{"channels"},
		Description: "Show a channel.",
		Handler:     channelsShow,
	})

	r.Register(api.Spec{
		Name:              "channels/update",
		Tags:              []string{"channels"},
		AppPermission:     "write:channels",
		RequireCredential: true,
		Description:       "Update a channel.",
		Handler:           channelsUpdate,
	})

	r.Register(api.Spec{
		Name:              "channels/follow",
		Tags:              []string{"channels"},
		AppPermission:     "write:channels",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Follow a channel.",
		Handler:           channelsFollow,
	})

	r.Register(api.Spec{
		Name:              "channels/unfollow",
		Tags:              []string{"channels"},
		AppPermission:     "write:channels",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Unfollow a channel.",
		Handler:           channelsUnfollow,
	})

	r.Register(api.Spec{
		Name:              "channels/followed",
		Tags:              []string{"channels", "account"},
		AppPermission:     "read:channels",
		RequireCredential: true,
		Description:       "List the channels the authenticated user follows.",
		Handler:           channelsFollowed,
	})

	r.Register(api.Spec{
		Name:              "channels/read",
		Tags:              []string{"channels"},
		AppPermission:     "read:channels",
		RequireCredential: true,
		Description:       "Mark a channel as read.",
		Handler:           channelsRead,
	})

	r.Register(api.Spec{
		Name:              "channels/owned",
		Tags:              []string{"channels", "account"},
		AppPermission:     "read:channels",
		RequireCredential: true,
		Description:       "List the channels the authenticated user owns.",
		Handler:           channelsOwned,
	})

	r.Register(api.Spec{
		Name:              "channels/favorite",
		Tags:              []string{"channels"},
		AppPermission:     "write:channels",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Favorite a channel.",
		Handler:           channelsFavorite,
	})

	r.Register(api.Spec{
		Name:              "channels/unfavorite",
		Tags:              []string{"channels"},
		AppPermission:     "write:channels",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Unfavorite a channel.",
		Handler:           channelsUnfavorite,
	})

	r.Register(api.Spec{
		Name:              "channels/my-favorites",
		Tags:              []string{"channels", "account"},
		AppPermission:     "read:channels",
		RequireCredential: true,
		Description:       "List the channels the authenticated user marked as favorites.",
		Handler:           channelsMyFavorites,
	})

	r.Register(api.Spec{
		Name:        "channels/featured",
		Tags:        []string{"channels"},
		Description: "List the channels that hold the newest notes.",
		Handler:     channelsFeatured,
	})

	r.Register(api.Spec{
		Name:        "channels/search",
		Tags:        []string{"channels"},
		Description: "Search for channels.",
		Handler:     channelsSearch,
	})

	r.Register(api.Spec{
		Name:        "channels/timeline",
		Tags:        []string{"notes", "channels"},
		Description: "Show the notes of a channel.",
		Handler:     channelsTimeline,
	})

	r.Register(api.Spec{
		Name:        "channels/members",
		Tags:        []string{"channels"},
		Description: "List the members of a channel.",
		Handler:     channelsMembers,
	})

	r.Register(api.Spec{
		Name:              "channels/member/update",
		Tags:              []string{"channels"},
		AppPermission:     "write:channels",
		RequireCredential: true,
		Description:       "Give a member of a channel another role.",
		Handler:           channelsMemberUpdate,
	})

	r.Register(api.Spec{
		Name:              "channels/member/remove",
		Tags:              []string{"channels"},
		AppPermission:     "write:channels",
		RequireCredential: true,
		Description:       "Remove an account from the members of a channel.",
		Handler:           channelsMemberRemove,
	})

	r.Register(api.Spec{
		Name:              "channels/thread/close",
		Tags:              []string{"channels", "notes"},
		AppPermission:     "write:channels",
		RequireCredential: true,
		Description:       "Open or close a thread of a channel.",
		Handler:           channelsThreadClose,
	})

	r.Register(api.Spec{
		Name:              "channels/thread/answer",
		Tags:              []string{"channels", "notes"},
		AppPermission:     "write:channels",
		RequireCredential: true,
		Description:       "Name or clear the accepted answer of a channel thread.",
		Handler:           channelsThreadAnswer,
	})

	r.Register(api.Spec{
		Name:              "channels/mute/create",
		Tags:              []string{"channels", "mute"},
		AppPermission:     "write:channels",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Mute a channel.",
		Handler:           channelsMuteCreate,
	})

	r.Register(api.Spec{
		Name:              "channels/mute/delete",
		Tags:              []string{"channels", "mute"},
		AppPermission:     "write:channels",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Unmute a channel.",
		Handler:           channelsMuteDelete,
	})

	r.Register(api.Spec{
		Name:              "channels/mute/list",
		Tags:              []string{"channels", "mute"},
		AppPermission:     "read:channels",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "List the channels the authenticated user muted.",
		Handler:           channelsMuteList,
	})
}
