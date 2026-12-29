/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"net/http"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerNativeExtendedRoutes binds the Miuno v1 routes of the operations that
// previously only had a Misskey compatibility path.
//
// The compatibility surface stays frozen, so the native route is the only thing
// this adds. The naming follows the routes that were already bound:
//
//   - collections are plural nouns, and the caller's own resources live under
//     /me (native_client.go: /me/blocks, /me/favorite-notes)
//   - a value that is either on or off is a sub-resource with PUT to set it and
//     DELETE to clear it (native.go: /market/items/{itemId}/like;
//     native_client.go: /channels/{id}/favorite)
//   - a lookup by an attribute other than the identifier is "lookup", and the
//     resource a caller searches is "search" (native_client.go:
//     /admin/users/lookup, /admin/queues/jobs/search)
//   - an account that is identified next to a collection of its own lives under
//     by-id, because /users/{userId} would shadow the fixed second segments
//     (/users/search, /users/lookup)
//
// Two paths are not the obvious one because the obvious one was already bound
// in native_client.go: admin/accounts/delete answers at /admin/accounts/by-id
// next to the older admin/delete-account at /admin/accounts/{userId}, and
// notes/replies answers at /notes/{noteId}/reply-thread because notes/children
// owns /notes/{noteId}/replies.
func registerNativeExtendedRoutes(r *api.Registry) {
	for _, route := range []struct {
		name, method, path string
	}{
		{"admin/accounts/delete", http.MethodDelete, "/admin/accounts/by-id/{userId}"},
		{"admin/get-index-stats", http.MethodGet, "/admin/database/indexes/stats"},
		{"admin/queue/stats", http.MethodGet, "/admin/queues/summary"},
		{"miuno/avatar-decoration/export", http.MethodPost, "/me/exports/avatar-decorations/zip"},
		{"miuno/avatar-decoration/import-zip", http.MethodPost, "/admin/avatar-decorations/imports"},
		{"miuno/emoji/export", http.MethodPost, "/me/exports/emojis/zip"},
		{"miuno/emoji/import-zip", http.MethodPost, "/admin/emojis/imports"},

		{"antennas/create", http.MethodPost, "/me/antennas"},
		{"antennas/delete", http.MethodDelete, "/me/antennas/{antennaId}"},
		{"antennas/list", http.MethodGet, "/me/antennas"},
		{"antennas/notes", http.MethodGet, "/me/antennas/{antennaId}/notes"},
		{"antennas/remove-note", http.MethodDelete, "/me/antennas/{antennaId}/notes/{noteId}"},
		{"antennas/show", http.MethodGet, "/me/antennas/{antennaId}"},
		{"antennas/update", http.MethodPatch, "/me/antennas/{antennaId}"},

		{"app/create", http.MethodPost, "/apps"},
		{"app/show", http.MethodGet, "/apps/{appId}"},

		{"auth/session/generate", http.MethodPost, "/miauth/sessions"},
		{"auth/session/userkey", http.MethodPost, "/miauth/sessions/{token}/access-token"},

		{"miuno/arcade/play", http.MethodPost, "/me/arcade/actions"},
		{"miuno/arcade/ranking", http.MethodGet, "/arcade/ranking"},
		{"miuno/lantern/finish", http.MethodPost, "/me/lantern/finish"},
		{"miuno/lantern/ranking", http.MethodGet, "/lantern/ranking"},
		{"miuno/lantern/start", http.MethodPost, "/me/lantern/start"},
		{"bubble-game/ranking", http.MethodGet, "/bubble-game/ranking"},
		{"bubble-game/register", http.MethodPost, "/bubble-game/scores"},

		{"channels/member/remove", http.MethodDelete, "/channels/{channelId}/members/{userId}"},
		{"channels/member/update", http.MethodPatch, "/channels/{channelId}/members/{userId}"},
		{"channels/members", http.MethodGet, "/channels/{channelId}/members"},
		{"channels/mute/list", http.MethodGet, "/me/muted-channels"},

		{"charts/user/reactions", http.MethodGet, "/users/by-id/{userId}/charts/reactions"},

		{"chat/history", http.MethodGet, "/me/chat/messages"},
		{"chat/messages/create-to-room", http.MethodPost, "/chat/rooms/{toRoomId}/messages"},
		{"chat/messages/create-to-user", http.MethodPost, "/chat/users/{toUserId}/messages"},
		{"chat/messages/delete", http.MethodDelete, "/chat/messages/{messageId}"},
		{"chat/messages/react", http.MethodPut, "/chat/messages/{messageId}/reaction"},
		{"chat/messages/room-timeline", http.MethodGet, "/chat/rooms/{roomId}/messages"},
		{"chat/messages/search", http.MethodPost, "/chat/messages/search"},
		{"chat/messages/show", http.MethodGet, "/chat/messages/{messageId}"},
		{"chat/messages/unreact", http.MethodDelete, "/chat/messages/{messageId}/reaction"},
		{"chat/messages/user-timeline", http.MethodGet, "/chat/users/{userId}/messages"},
		{"chat/read-all", http.MethodPost, "/me/chat/read"},
		{"chat/rooms/create", http.MethodPost, "/chat/rooms"},
		{"chat/rooms/delete", http.MethodDelete, "/chat/rooms/{roomId}"},
		{"chat/rooms/invitations/create", http.MethodPost, "/chat/rooms/{roomId}/invitations"},
		{"chat/rooms/invitations/ignore", http.MethodDelete, "/me/chat/invitations/{roomId}"},
		{"chat/rooms/invitations/inbox", http.MethodGet, "/me/chat/invitations"},
		{"chat/rooms/invitations/outbox", http.MethodGet, "/chat/rooms/{roomId}/invitations"},
		{"chat/rooms/join", http.MethodPut, "/chat/rooms/{roomId}/membership"},
		{"chat/rooms/joining", http.MethodGet, "/me/chat/joining-rooms"},
		{"chat/rooms/leave", http.MethodDelete, "/chat/rooms/{roomId}/membership"},
		{"chat/rooms/members", http.MethodGet, "/chat/rooms/{roomId}/members"},
		{"chat/rooms/mute", http.MethodPut, "/chat/rooms/{roomId}/mute"},
		{"chat/rooms/owned", http.MethodGet, "/me/chat/owned-rooms"},
		{"chat/rooms/show", http.MethodGet, "/chat/rooms/{roomId}"},
		{"chat/rooms/update", http.MethodPatch, "/chat/rooms/{roomId}"},

		{"clips/create", http.MethodPost, "/clips"},
		{"clips/delete", http.MethodDelete, "/clips/{clipId}"},
		{"clips/list", http.MethodGet, "/me/clips"},
		{"clips/show", http.MethodGet, "/clips/{clipId}"},
		{"clips/update", http.MethodPatch, "/clips/{clipId}"},
		{"clips/add-note", http.MethodPut, "/clips/{clipId}/notes/{noteId}"},
		{"clips/remove-note", http.MethodDelete, "/clips/{clipId}/notes/{noteId}"},
		{"clips/notes", http.MethodGet, "/clips/{clipId}/notes"},
		{"clips/favorite", http.MethodPut, "/clips/{clipId}/favorite"},
		{"clips/unfavorite", http.MethodDelete, "/clips/{clipId}/favorite"},
		{"clips/my-favorites", http.MethodGet, "/me/favorite-clips"},
		{"notes/clips", http.MethodGet, "/notes/{noteId}/clips"},

		{"drive/files/attached-chat-messages", http.MethodGet, "/drive/files/{fileId}/chat-messages"},
		{"drive/files/check-existence", http.MethodGet, "/drive/files/existence"},
		{"drive/files/find", http.MethodGet, "/drive/files/lookup"},
		{"drive/files/find-by-hash", http.MethodGet, "/drive/files/by-hash"},
		{"drive/folders/find", http.MethodGet, "/drive/folders/lookup"},

		{"federation/followers", http.MethodGet, "/federation/instances/{host}/followers"},
		{"federation/following", http.MethodGet, "/federation/instances/{host}/following"},
		{"federation/users", http.MethodGet, "/federation/instances/{host}/users"},

		{"flash/create", http.MethodPost, "/flash/posts"},
		{"flash/delete", http.MethodDelete, "/flash/posts/{flashId}"},
		{"flash/update", http.MethodPatch, "/flash/posts/{flashId}"},
		{"flash/show", http.MethodGet, "/flash/posts/{flashId}"},
		{"flash/featured", http.MethodGet, "/flash/featured"},
		{"flash/like", http.MethodPut, "/flash/posts/{flashId}/like"},
		{"flash/unlike", http.MethodDelete, "/flash/posts/{flashId}/like"},
		{"flash/search", http.MethodPost, "/flash/posts/search"},
		{"flash/my", http.MethodGet, "/me/flash/posts"},
		{"flash/my-likes", http.MethodGet, "/me/flash/likes"},

		{"following/update-all", http.MethodPatch, "/me/following"},

		{"gallery/featured", http.MethodGet, "/gallery/featured"},
		{"gallery/popular", http.MethodGet, "/gallery/popular"},
		{"gallery/posts", http.MethodGet, "/gallery/posts"},
		{"gallery/posts/create", http.MethodPost, "/gallery/posts"},
		{"gallery/posts/delete", http.MethodDelete, "/gallery/posts/{postId}"},
		{"gallery/posts/like", http.MethodPut, "/gallery/posts/{postId}/like"},
		{"gallery/posts/show", http.MethodGet, "/gallery/posts/{postId}"},
		{"gallery/posts/unlike", http.MethodDelete, "/gallery/posts/{postId}/like"},
		{"gallery/posts/update", http.MethodPatch, "/gallery/posts/{postId}"},

		{"hashtags/show", http.MethodGet, "/hashtags/{tag}"},

		{"i/authorized-apps", http.MethodGet, "/me/authorized-apps"},
		{"i/export-antennas", http.MethodPost, "/me/exports/antennas"},
		{"i/export-clips", http.MethodPost, "/me/exports/clips"},
		{"i/export-user-lists", http.MethodPost, "/me/exports/user-lists"},
		{"i/import-antennas", http.MethodPost, "/me/imports/antennas"},
		{"i/import-user-lists", http.MethodPost, "/me/imports/user-lists"},
		{"i/gallery/likes", http.MethodGet, "/me/gallery/likes"},
		{"i/gallery/posts", http.MethodGet, "/me/gallery/posts"},
		{"i/page-likes", http.MethodGet, "/me/page-likes"},
		{"i/pages", http.MethodGet, "/me/pages"},
		{"my/apps", http.MethodGet, "/me/owned-apps"},

		{"endpoint", http.MethodGet, "/meta/endpoints/{endpoint}"},
		{"endpoints", http.MethodGet, "/meta/endpoints"},
		{"ping", http.MethodGet, "/ping"},

		{"notes/polls/recommendation", http.MethodGet, "/notes/polls/recommendation"},
		{"notes/replies", http.MethodGet, "/notes/{noteId}/reply-thread"},
		{"notes/revisions", http.MethodGet, "/notes/{noteId}/revisions"},
		{"notes/unrenote", http.MethodDelete, "/notes/{noteId}/renotes/mine"},
		{"notes/user-list-timeline", http.MethodGet, "/me/lists/{listId}/notes"},
		{"promo/read", http.MethodPost, "/promos/{noteId}/read"},

		{"notifications/create", http.MethodPost, "/notifications"},

		{"page-push", http.MethodPost, "/pages/{pageId}/pushes"},

		{"pages/create", http.MethodPost, "/pages"},
		{"pages/delete", http.MethodDelete, "/pages/{pageId}"},
		{"pages/featured", http.MethodGet, "/pages/featured"},
		{"pages/like", http.MethodPut, "/pages/{pageId}/like"},
		{"pages/unlike", http.MethodDelete, "/pages/{pageId}/like"},
		{"pages/show", http.MethodPost, "/pages/lookup"},
		{"pages/update", http.MethodPatch, "/pages/{pageId}"},

		{"reversi/cancel-match", http.MethodDelete, "/reversi/match-requests"},
		{"reversi/games", http.MethodGet, "/reversi/games"},
		{"reversi/invitations", http.MethodGet, "/me/reversi/invitations"},
		{"reversi/match", http.MethodPost, "/reversi/match-requests"},
		{"reversi/show-game", http.MethodGet, "/reversi/games/{gameId}"},
		{"reversi/surrender", http.MethodPost, "/reversi/games/{gameId}/surrender"},
		{"reversi/verify", http.MethodPost, "/reversi/games/{gameId}/verification"},

		{"users/clips", http.MethodGet, "/users/by-id/{userId}/clips"},
		{"users/flashs", http.MethodGet, "/users/by-id/{userId}/flash/posts"},
		{"users/gallery/posts", http.MethodGet, "/users/by-id/{userId}/gallery/posts"},
		{"users/get-frequently-replied-users", http.MethodGet, "/users/by-id/{userId}/frequently-replied-users"},
		{"users/pages", http.MethodGet, "/users/by-id/{userId}/pages"},
		{"users/recommendation", http.MethodGet, "/users/recommendations"},
		{"users/relation", http.MethodGet, "/users/by-id/{userId}/relation"},

		{"users/lists/create", http.MethodPost, "/me/lists"},
		{"users/lists/create-from-public", http.MethodPost, "/me/lists/import"},
		{"users/lists/delete", http.MethodDelete, "/me/lists/{listId}"},
		{"users/lists/favorite", http.MethodPut, "/me/lists/{listId}/favorite"},
		{"users/lists/unfavorite", http.MethodDelete, "/me/lists/{listId}/favorite"},
		{"users/lists/get-memberships", http.MethodGet, "/me/lists/{listId}/memberships"},
		{"users/lists/list", http.MethodGet, "/me/lists"},
		{"users/lists/pull", http.MethodDelete, "/me/lists/{listId}/members/{userId}"},
		{"users/lists/push", http.MethodPut, "/me/lists/{listId}/members/{userId}"},
		{"users/lists/show", http.MethodGet, "/me/lists/{listId}"},
		{"users/lists/update", http.MethodPatch, "/me/lists/{listId}"},
		{"users/lists/update-membership", http.MethodPatch, "/me/lists/{listId}/members/{userId}"},

		{"reset-db", http.MethodPost, "/dev/reset-db"},
		{"test", http.MethodPost, "/dev/test"},
	} {
		r.SetNativeRoute(route.name, api.NativeRoute{Method: route.method, Path: route.path})
	}
}
