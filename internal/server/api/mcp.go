/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package api

import "sort"

// MCPAllowedRead is the set of read-only endpoints exposed through MCP.
//
// The list is explicit rather than derived from the registry: administrative,
// credential, token, webhook, import/export and upload endpoints are never
// reachable through the model interface, even if an endpoint is added to the
// registry later.
var MCPAllowedRead = []string{
	"meta",
	"i",
	"i/notifications",
	"i/notifications-grouped",
	"i/favorites",
	"i/pages",
	"i/gallery/likes",
	"i/gallery/posts",
	"announcements",
	"announcements/show",
	"notes/show",
	"notes/show-partial-bulk",
	"notes/children",
	"notes/clips",
	"notes/conversation",
	"notes/featured",
	"notes/global-timeline",
	"notes/bubble-timeline",
	"notes/hybrid-timeline",
	"notes/local-timeline",
	"notes/timeline",
	"notes/user-list-timeline",
	"notes/mentions",
	"notes/reactions",
	"notes/renotes",
	"notes/replies",
	"notes/revisions",
	"notes/search",
	"notes/search-by-tag",
	"notes/state",
	"notes/polls/recommendation",
	"notes/drafts/count",
	"notes/drafts/list",
	"users/show",
	"users/search",
	"users/search-by-username-and-host",
	"users/achievements",
	"users/clips",
	"users/featured-notes",
	"users/followers",
	"users/following",
	"users/gallery/posts",
	"users/notes",
	"users/pages",
	"users/reactions",
	"users/relation",
	"users/recommendation",
	"hashtags/list",
	"hashtags/search",
	"hashtags/show",
	"hashtags/trend",
	"hashtags/users",
	"emojis",
	"pinned-users",
	"federation/stats",
	"federation/instances",
	"federation/show-instance",
	"federation/users",
	"drive/files",
	"drive/files/show",
	"drive/files/find",
	"drive/files/find-by-hash",
	"drive/files/check-existence",
	"drive/files/attached-notes",
	"drive/folders",
	"drive/folders/show",
	"drive/folders/find",
	"following/list",
	"following/requests/list",
	"following/requests/sent",
	"blocking/list",
	"mute/list",
	"renote-mute/list",
	"users/lists/list",
	"users/lists/show",
	"users/lists/get-memberships",
	"channels/show",
	"channels/search",
	"channels/featured",
	"channels/followed",
	"channels/timeline",
	"channels/members",
	"channels/owned",
	"channels/my-favorites",
	"channels/mute/list",
	"clips/show",
	"clips/list",
	"clips/notes",
	"clips/my-favorites",
	"pages/show",
	"pages/featured",
}

// MCPAllowedWrite is the set of mutating endpoints exposed through MCP.
//
// Only ordinary social actions are allowed. Account security, moderation,
// federation control and administrative operations remain outside this list.
var MCPAllowedWrite = []string{
	"notes/create",
	"notes/delete",
	"notes/edit",
	"notes/favorites/create",
	"notes/favorites/delete",
	"notes/reactions/create",
	"notes/reactions/delete",
	"notes/polls/refresh",
	"notes/polls/vote",
	"notes/unrenote",
	"notes/thread-muting/create",
	"notes/thread-muting/delete",
	"notes/drafts/create",
	"notes/drafts/update",
	"notes/drafts/delete",
	"following/create",
	"following/delete",
	"following/update",
	"following/invalidate",
	"following/requests/accept",
	"following/requests/reject",
	"following/requests/cancel",
	"blocking/create",
	"blocking/delete",
	"mute/create",
	"mute/delete",
	"renote-mute/create",
	"renote-mute/delete",
	"users/lists/create",
	"users/lists/update",
	"users/lists/delete",
	"users/lists/favorite",
	"users/lists/unfavorite",
	"users/lists/push",
	"users/lists/pull",
	"users/lists/create-from-public",
	"users/lists/update-membership",
	"users/update-memo",
	"i/update",
	"i/pin",
	"i/unpin",
	"i/read-announcement",
	"channels/create",
	"channels/update",
	"channels/follow",
	"channels/unfollow",
	"channels/favorite",
	"channels/unfavorite",
	"channels/mute/create",
	"channels/mute/delete",
	"channels/read",
	"clips/create",
	"clips/update",
	"clips/delete",
	"clips/favorite",
	"clips/unfavorite",
	"clips/add-note",
	"clips/remove-note",
	"gallery/posts/create",
	"gallery/posts/update",
	"gallery/posts/delete",
	"gallery/posts/like",
	"gallery/posts/unlike",
	"pages/create",
	"pages/update",
	"pages/delete",
	"pages/like",
	"pages/unlike",
	"drive/folders/create",
	"drive/folders/update",
	"drive/folders/delete",
	"drive/files/update",
	"drive/files/delete",
}

// MCPOAuthScopePermissions expands OAuth scopes of the MCP endpoint to the
// application permissions of the allowlisted endpoints.
func MCPOAuthScopePermissions(registry *Registry, scopes []string) []string {
	if registry == nil {
		registry = Default
	}
	if registry == nil {
		return nil
	}
	seen := make(map[string]bool)
	add := func(names []string) {
		for _, name := range names {
			spec, ok := registry.Lookup(name)
			if !ok || spec.AppPermission == "" {
				continue
			}
			seen[spec.AppPermission] = true
		}
	}
	for _, scope := range scopes {
		switch scope {
		case "read":
			add(MCPAllowedRead)
		case "write":
			add(MCPAllowedWrite)
		}
	}
	out := make([]string, 0, len(seen))
	for permission := range seen {
		out = append(out, permission)
	}
	sort.Strings(out)
	return out
}
