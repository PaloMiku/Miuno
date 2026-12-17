/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"net/http"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerNativeClientRoutes binds the operations used by the bundled clients.
func registerNativeClientRoutes(r *api.Registry) {
	for _, route := range []struct {
		name, method, path string
	}{
		{"admin/abuse-report/notification-recipient/create", http.MethodPost, "/admin/abuse-report-recipients"},
		{"admin/abuse-report/notification-recipient/delete", http.MethodDelete, "/admin/abuse-report-recipients/{id}"},
		{"admin/abuse-report/notification-recipient/list", http.MethodPost, "/admin/abuse-report-recipients/search"},
		{"admin/abuse-report/notification-recipient/show", http.MethodGet, "/admin/abuse-report-recipients/{id}"},
		{"admin/abuse-report/notification-recipient/update", http.MethodPatch, "/admin/abuse-report-recipients/{id}"},

		{"admin/abuse-user-reports", http.MethodGet, "/admin/abuse-reports"},

		{"admin/accounts/create", http.MethodPost, "/admin/accounts"},
		{"admin/accounts/find-by-email", http.MethodPost, "/admin/accounts/lookup-by-email"},

		{"admin/ad/create", http.MethodPost, "/admin/ads"},
		{"admin/ad/delete", http.MethodDelete, "/admin/ads/{id}"},
		{"admin/ad/list", http.MethodGet, "/admin/ads"},
		{"admin/ad/update", http.MethodPatch, "/admin/ads/{id}"},

		{"admin/announcements/create", http.MethodPost, "/admin/announcements"},
		{"admin/announcements/delete", http.MethodDelete, "/admin/announcements/{id}"},
		{"admin/announcements/list", http.MethodPost, "/admin/announcements/search"},
		{"admin/announcements/update", http.MethodPatch, "/admin/announcements/{id}"},

		{"admin/avatar-decorations/create", http.MethodPost, "/admin/avatar-decorations"},
		{"admin/avatar-decorations/delete", http.MethodDelete, "/admin/avatar-decorations/{id}"},
		{"admin/avatar-decorations/list", http.MethodGet, "/admin/avatar-decorations"},
		{"admin/avatar-decorations/update", http.MethodPatch, "/admin/avatar-decorations/{id}"},

		{"admin/captcha/current", http.MethodGet, "/admin/captcha"},
		{"admin/captcha/save", http.MethodPatch, "/admin/captcha"},

		{"admin/delete-account", http.MethodDelete, "/admin/accounts/{userId}"},

		{"admin/delete-all-files-of-a-user", http.MethodPost, "/admin/users/by-id/{userId}/files/delete"},

		{"admin/drive/clean-remote-files", http.MethodPost, "/admin/drive/clean-remote-files"},
		{"admin/drive/cleanup", http.MethodPost, "/admin/drive/cleanup"},
		{"admin/drive/files", http.MethodGet, "/admin/drive/files"},
		{"admin/drive/show-file", http.MethodGet, "/admin/drive/files/{fileId}"},

		{"admin/emoji/add", http.MethodPost, "/admin/emojis"},
		{"admin/emoji/add-aliases-bulk", http.MethodPost, "/admin/emojis/add-aliases-bulk"},
		{"admin/emoji/copy", http.MethodPost, "/admin/emojis/copy"},
		{"admin/emoji/delete", http.MethodDelete, "/admin/emojis/{id}"},
		{"admin/emoji/delete-bulk", http.MethodPost, "/admin/emojis/delete-bulk"},
		{"admin/emoji/import-zip", http.MethodPost, "/admin/emojis/import-zip"},
		{"admin/emoji/list", http.MethodGet, "/admin/emojis"},
		{"admin/emoji/list-remote", http.MethodGet, "/admin/emojis/remote"},
		{"admin/emoji/remove-aliases-bulk", http.MethodPost, "/admin/emojis/remove-aliases-bulk"},
		{"admin/emoji/set-aliases-bulk", http.MethodPost, "/admin/emojis/set-aliases-bulk"},
		{"admin/emoji/set-category-bulk", http.MethodPost, "/admin/emojis/set-category-bulk"},
		{"admin/emoji/set-license-bulk", http.MethodPost, "/admin/emojis/set-license-bulk"},
		{"admin/emoji/update", http.MethodPatch, "/admin/emojis/{id}"},

		{"admin/federation/delete-all-files", http.MethodPost, "/admin/federation/delete-all-files"},
		{"admin/federation/refresh-remote-instance-metadata", http.MethodPost, "/admin/federation/refresh-remote-instance-metadata"},
		{"admin/federation/remove-all-following", http.MethodPost, "/admin/federation/remove-all-following"},
		{"admin/federation/update-instance", http.MethodPost, "/admin/federation/update-instance"},

		{"admin/forward-abuse-user-report", http.MethodPost, "/admin/abuse-reports/forward"},

		{"admin/get-table-stats", http.MethodGet, "/admin/database/tables"},

		{"admin/get-user-ips", http.MethodGet, "/admin/users/by-id/{userId}/ip-history"},

		{"admin/invite/create", http.MethodPost, "/admin/invitations"},
		{"admin/invite/list", http.MethodGet, "/admin/invitations"},

		{"admin/meta", http.MethodGet, "/admin/instance"},
		{"admin/notes/lotteries/list", http.MethodGet, "/admin/note-lotteries"},
		{"admin/notes/lotteries/cancel", http.MethodPost, "/admin/note-lotteries/{lotteryId}/cancel"},

		{"admin/performance", http.MethodGet, "/admin/performance"},
		{"admin/promo/create", http.MethodPost, "/admin/promotions"},

		{"admin/queue/clear", http.MethodPost, "/admin/queues/clear"},
		{"admin/queue/deliver-delayed", http.MethodGet, "/admin/queues/deliver/delayed"},
		{"admin/queue/inbox-delayed", http.MethodGet, "/admin/queues/inbox/delayed"},
		{"admin/queue/jobs", http.MethodPost, "/admin/queues/jobs/search"},
		{"admin/queue/pause", http.MethodPost, "/admin/queues/pause"},
		{"admin/queue/promote-jobs", http.MethodPost, "/admin/queues/jobs/promote"},
		{"admin/queue/queue-stats", http.MethodGet, "/admin/queues/stats"},
		{"admin/queue/queues", http.MethodGet, "/admin/queues"},
		{"admin/queue/remove-job", http.MethodPost, "/admin/queues/jobs/remove"},
		{"admin/queue/resume", http.MethodPost, "/admin/queues/resume"},
		{"admin/queue/retry-job", http.MethodPost, "/admin/queues/jobs/retry"},
		{"admin/queue/show-job", http.MethodGet, "/admin/queues/jobs/lookup"},
		{"admin/queue/show-job-logs", http.MethodGet, "/admin/queues/jobs/logs"},

		{"admin/relays/add", http.MethodPost, "/admin/relays"},
		{"admin/relays/list", http.MethodGet, "/admin/relays"},
		{"admin/relays/remove", http.MethodPost, "/admin/relays/remove"},

		{"admin/reset-password", http.MethodPost, "/admin/reset-password"},

		{"admin/resolve-abuse-user-report", http.MethodPost, "/admin/abuse-reports/resolve"},

		{"admin/roles/assign", http.MethodPost, "/admin/roles/assign"},
		{"admin/roles/create", http.MethodPost, "/admin/roles"},
		{"admin/roles/delete", http.MethodDelete, "/admin/roles/{roleId}"},
		{"admin/roles/list", http.MethodGet, "/admin/roles"},
		{"admin/roles/show", http.MethodGet, "/admin/roles/{roleId}"},
		{"admin/roles/unassign", http.MethodPost, "/admin/roles/unassign"},
		{"admin/roles/update", http.MethodPatch, "/admin/roles/{roleId}"},
		{"admin/roles/update-default-policies", http.MethodPatch, "/admin/policies"},
		{"admin/roles/users", http.MethodGet, "/admin/roles/{roleId}/users"},

		{"admin/send-email", http.MethodPost, "/admin/send-email"},

		{"admin/server-info", http.MethodGet, "/admin/server"},

		{"admin/show-moderation-logs", http.MethodGet, "/admin/moderation-logs"},

		{"admin/show-user", http.MethodPost, "/admin/users/lookup"},

		{"admin/show-users", http.MethodPost, "/admin/users/search"},

		{"admin/suspend-user", http.MethodPost, "/admin/users/by-id/{userId}/suspend"},

		{"admin/system-webhook/create", http.MethodPost, "/admin/system-webhooks"},
		{"admin/system-webhook/delete", http.MethodDelete, "/admin/system-webhooks/{id}"},
		{"admin/system-webhook/list", http.MethodPost, "/admin/system-webhooks/search"},
		{"admin/system-webhook/show", http.MethodGet, "/admin/system-webhooks/{id}"},
		{"admin/system-webhook/test", http.MethodPost, "/admin/system-webhooks/{webhookId}/test"},
		{"admin/system-webhook/update", http.MethodPatch, "/admin/system-webhooks/{id}"},

		{"admin/unset-mfa", http.MethodPost, "/admin/unset-mfa"},

		{"admin/unset-user-avatar", http.MethodPost, "/admin/unset-user-avatar"},

		{"admin/unset-user-banner", http.MethodPost, "/admin/unset-user-banner"},

		{"admin/unsuspend-user", http.MethodPost, "/admin/users/by-id/{userId}/unsuspend"},

		{"admin/update-abuse-user-report", http.MethodPost, "/admin/abuse-reports/update"},

		{"admin/update-meta", http.MethodPatch, "/admin/instance"},

		{"admin/update-proxy-account", http.MethodPost, "/admin/update-proxy-account"},

		{"admin/update-user-note", http.MethodPatch, "/admin/users/by-id/{userId}/moderator-note"},

		{"announcements", http.MethodGet, "/announcements"},
		{"announcements/show", http.MethodGet, "/announcements/{announcementId}"},

		{"ap/get", http.MethodPost, "/federation/documents/lookup"},
		{"ap/show", http.MethodPost, "/federation/objects/resolve"},

		{"auth/accept", http.MethodPost, "/app-authorizations/accept"},
		{"auth/session/show", http.MethodPost, "/app-authorizations/sessions/lookup"},

		{"blocking/create", http.MethodPost, "/me/blocks"},
		{"blocking/delete", http.MethodDelete, "/me/blocks/{userId}"},
		{"blocking/list", http.MethodGet, "/me/blocks"},

		{"channels/create", http.MethodPost, "/channels"},
		{"channels/favorite", http.MethodPost, "/channels/{channelId}/favorite"},
		{"channels/featured", http.MethodGet, "/channels/featured"},
		{"channels/follow", http.MethodPost, "/channels/{channelId}/follow"},
		{"channels/followed", http.MethodGet, "/me/followed-channels"},
		{"channels/mute/create", http.MethodPost, "/channels/{channelId}/mute"},
		{"channels/mute/delete", http.MethodDelete, "/channels/{channelId}/mute"},
		{"channels/my-favorites", http.MethodGet, "/me/favorite-channels"},
		{"channels/owned", http.MethodGet, "/me/channels"},
		{"channels/read", http.MethodPost, "/channels/{channelId}/read"},
		{"channels/search", http.MethodGet, "/channels/search"},
		{"channels/show", http.MethodGet, "/channels/{channelId}"},
		{"channels/thread/answer", http.MethodPost, "/channel-threads/{noteId}/answer"},
		{"channels/thread/close", http.MethodPost, "/channel-threads/{noteId}/closure"},
		{"channels/timeline", http.MethodGet, "/channels/{channelId}/notes"},
		{"channels/unfavorite", http.MethodDelete, "/channels/{channelId}/favorite"},
		{"channels/unfollow", http.MethodDelete, "/channels/{channelId}/follow"},
		{"channels/update", http.MethodPatch, "/channels/{channelId}"},

		{"charts/active-users", http.MethodGet, "/charts/active-users"},
		{"charts/ap-request", http.MethodGet, "/charts/ap-request"},
		{"charts/drive", http.MethodGet, "/charts/drive"},
		{"charts/federation", http.MethodGet, "/charts/federation"},
		{"charts/instance", http.MethodGet, "/charts/instance"},
		{"charts/notes", http.MethodGet, "/charts/notes"},
		{"charts/user/drive", http.MethodGet, "/charts/user/drive"},
		{"charts/user/following", http.MethodGet, "/charts/user/following"},
		{"charts/user/notes", http.MethodGet, "/charts/user/notes"},
		{"charts/user/pv", http.MethodGet, "/charts/user/pv"},
		{"charts/users", http.MethodGet, "/charts/users"},

		{"drive", http.MethodGet, "/me/drive"},
		{"drive/files", http.MethodGet, "/drive/files"},
		{"drive/files/attached-notes", http.MethodGet, "/drive/files/{fileId}/notes"},
		{"drive/files/create", http.MethodPost, "/drive/files"},
		{"drive/files/delete", http.MethodDelete, "/drive/files/{fileId}"},
		{"drive/files/move-bulk", http.MethodPost, "/drive/files/move"},
		{"drive/files/show", http.MethodGet, "/drive/files/{fileId}"},
		{"drive/files/update", http.MethodPatch, "/drive/files/{fileId}"},
		{"drive/files/upload-from-url", http.MethodPost, "/drive/uploads"},
		{"drive/folders", http.MethodGet, "/drive/folders"},
		{"drive/folders/create", http.MethodPost, "/drive/folders"},
		{"drive/folders/delete", http.MethodDelete, "/drive/folders/{folderId}"},
		{"drive/folders/show", http.MethodGet, "/drive/folders/{folderId}"},
		{"drive/folders/update", http.MethodPatch, "/drive/folders/{folderId}"},
		{"drive/stream", http.MethodGet, "/drive/files/recent"},

		{"email-address/available", http.MethodPost, "/accounts/email-availability"},

		{"emoji", http.MethodGet, "/emojis/lookup"},

		{"emojis", http.MethodGet, "/emojis"},

		{"export-custom-emojis", http.MethodPost, "/me/exports/emojis"},

		{"federation/instances", http.MethodGet, "/federation/instances"},
		{"federation/show-instance", http.MethodGet, "/federation/instances/{host}"},
		{"federation/stats", http.MethodGet, "/federation/stats"},
		{"federation/update-remote-user", http.MethodPost, "/federation/users/refresh"},

		{"fetch-external-resources", http.MethodPost, "/external-resources/lookup"},

		{"fetch-rss", http.MethodGet, "/feeds/rss"},

		{"following/create", http.MethodPost, "/me/following"},
		{"following/delete", http.MethodPost, "/me/following/remove"},
		{"following/invalidate", http.MethodPost, "/me/followers/remove"},
		{"following/list", http.MethodGet, "/following"},
		{"following/requests/accept", http.MethodPost, "/me/follow-requests/accept"},
		{"following/requests/cancel", http.MethodPost, "/me/sent-follow-requests/cancel"},
		{"following/requests/list", http.MethodGet, "/me/follow-requests"},
		{"following/requests/reject", http.MethodPost, "/me/follow-requests/reject"},
		{"following/requests/sent", http.MethodGet, "/me/sent-follow-requests"},
		{"following/update", http.MethodPatch, "/me/following/{userId}"},

		{"get-avatar-decorations", http.MethodGet, "/avatar-decorations"},

		{"get-online-users-count", http.MethodGet, "/instance/online-users"},

		{"hashtags/list", http.MethodGet, "/hashtags"},
		{"hashtags/search", http.MethodGet, "/hashtags/search"},
		{"hashtags/trend", http.MethodGet, "/hashtags/trend"},
		{"hashtags/users", http.MethodGet, "/hashtags/users"},

		{"i", http.MethodGet, "/me"},
		{"i/2fa/done", http.MethodPost, "/me/two-factor/done"},
		{"i/2fa/key-done", http.MethodPost, "/me/two-factor/key-done"},
		{"i/2fa/password-less", http.MethodPost, "/me/two-factor/password-less"},
		{"i/2fa/register", http.MethodPost, "/me/two-factor/register"},
		{"i/2fa/register-key", http.MethodPost, "/me/two-factor/register-key"},
		{"i/2fa/remove-key", http.MethodPost, "/me/two-factor/remove-key"},
		{"i/2fa/unregister", http.MethodPost, "/me/two-factor/unregister"},
		{"i/2fa/update-key", http.MethodPost, "/me/two-factor/update-key"},
		{"i/apps", http.MethodGet, "/me/apps"},
		{"i/change-password", http.MethodPatch, "/me/password"},
		{"i/claim-achievement", http.MethodPost, "/me/achievements"},
		{"i/delete-account", http.MethodPost, "/me/deletion"},
		{"i/export-blocking", http.MethodPost, "/me/exports/blocking"},
		{"i/export-favorites", http.MethodPost, "/me/exports/favorites"},
		{"i/export-following", http.MethodPost, "/me/exports/following"},
		{"i/export-mute", http.MethodPost, "/me/exports/mute"},
		{"i/export-notes", http.MethodPost, "/me/exports/notes"},
		{"i/favorites", http.MethodGet, "/me/favorite-notes"},
		{"i/import-blocking", http.MethodPost, "/me/imports/blocking"},
		{"i/import-following", http.MethodPost, "/me/imports/following"},
		{"i/import-muting", http.MethodPost, "/me/imports/muting"},
		{"i/move", http.MethodPost, "/me/migration"},
		{"i/notifications", http.MethodPost, "/me/notifications/search"},
		{"i/notifications-grouped", http.MethodPost, "/me/notifications/grouped/search"},
		{"i/pin", http.MethodPost, "/me/pinned-notes/{noteId}"},
		{"i/read-announcement", http.MethodPost, "/announcements/{announcementId}/read"},
		{"i/regenerate-token", http.MethodPost, "/me/session-token/rotate"},
		{"i/registry/get", http.MethodPost, "/me/registry/lookup"},
		{"i/registry/get-all", http.MethodPost, "/me/registry/entries"},
		{"i/registry/get-detail", http.MethodPost, "/me/registry/detail"},
		{"i/registry/keys", http.MethodPost, "/me/registry/keys"},
		{"i/registry/keys-with-type", http.MethodPost, "/me/registry/keys-with-type"},
		{"i/registry/remove", http.MethodPost, "/me/registry/remove"},
		{"i/registry/scopes-with-domain", http.MethodPost, "/me/registry/scopes"},
		{"i/registry/set", http.MethodPatch, "/me/registry"},
		{"i/revoke-token", http.MethodPost, "/me/app-tokens/revoke"},
		{"i/signin-history", http.MethodGet, "/me/sessions/history"},
		{"i/unpin", http.MethodDelete, "/me/pinned-notes/{noteId}"},
		{"i/update", http.MethodPatch, "/me"},
		{"i/update-email", http.MethodPatch, "/me/email"},
		{"i/webhooks/create", http.MethodPost, "/me/webhooks"},
		{"i/webhooks/delete", http.MethodDelete, "/me/webhooks/{webhookId}"},
		{"i/webhooks/list", http.MethodGet, "/me/webhooks"},
		{"i/webhooks/show", http.MethodGet, "/me/webhooks/{webhookId}"},
		{"i/webhooks/test", http.MethodPost, "/me/webhooks/test"},
		{"i/webhooks/update", http.MethodPatch, "/me/webhooks/{webhookId}"},

		{"invite/create", http.MethodPost, "/me/invitations"},
		{"invite/delete", http.MethodDelete, "/me/invitations/{inviteId}"},
		{"invite/limit", http.MethodGet, "/me/invitations/limit"},
		{"invite/list", http.MethodGet, "/me/invitations"},

		{"meta", http.MethodGet, "/instance"},

		{"miauth/gen-token", http.MethodPost, "/miauth/tokens"},

		{"mute/create", http.MethodPost, "/me/mutes"},
		{"mute/delete", http.MethodDelete, "/me/mutes/{userId}"},
		{"mute/list", http.MethodGet, "/me/mutes"},

		{"notes/children", http.MethodGet, "/notes/{noteId}/replies"},
		{"notes/conversation", http.MethodGet, "/notes/{noteId}/conversation"},
		{"notes/create", http.MethodPost, "/notes"},
		{"notes/delete", http.MethodDelete, "/notes/{noteId}"},
		{"notes/lotteries/cancel", http.MethodPost, "/note-lotteries/{lotteryId}/cancel"},
		{"notes/lotteries/join", http.MethodPost, "/note-lotteries/{lotteryId}/join"},
		{"notes/lotteries/leave", http.MethodPost, "/note-lotteries/{lotteryId}/leave"},
		{"notes/lotteries/my-participation", http.MethodGet, "/me/note-lotteries/{lotteryId}/participation"},
		{"notes/lotteries/participants", http.MethodGet, "/note-lotteries/{lotteryId}/participants"},
		{"notes/lotteries/show", http.MethodGet, "/note-lotteries/{lotteryId}"},
		{"notes/drafts/count", http.MethodGet, "/me/note-drafts/count"},
		{"notes/drafts/create", http.MethodPost, "/me/note-drafts"},
		{"notes/drafts/delete", http.MethodDelete, "/me/note-drafts/{draftId}"},
		{"notes/drafts/list", http.MethodGet, "/me/note-drafts"},
		{"notes/drafts/update", http.MethodPatch, "/me/note-drafts/{draftId}"},
		{"notes/edit", http.MethodPatch, "/notes/{noteId}"},
		{"notes/favorites/create", http.MethodPost, "/me/favorite-notes/{noteId}"},
		{"notes/favorites/delete", http.MethodDelete, "/me/favorite-notes/{noteId}"},
		{"notes/featured", http.MethodGet, "/notes/featured"},
		{"notes/global-timeline", http.MethodGet, "/timelines/global"},
		{"notes/hybrid-timeline", http.MethodGet, "/timelines/social"},
		{"notes/local-timeline", http.MethodGet, "/timelines/local"},
		{"notes/mentions", http.MethodGet, "/me/mentions"},
		{"notes/polls/vote", http.MethodPost, "/notes/{noteId}/poll/votes"},
		{"notes/reactions", http.MethodGet, "/notes/{noteId}/reactions"},
		{"notes/reactions/create", http.MethodPost, "/notes/{noteId}/reactions"},
		{"notes/reactions/delete", http.MethodDelete, "/notes/{noteId}/reactions/mine"},
		{"notes/renotes", http.MethodGet, "/notes/{noteId}/renotes"},
		{"notes/search", http.MethodGet, "/notes/search"},
		{"notes/search-by-tag", http.MethodPost, "/notes/search/by-tag"},
		{"notes/show", http.MethodGet, "/notes/{noteId}"},
		{"notes/show-partial-bulk", http.MethodPost, "/notes/lookup/bulk"},
		{"notes/state", http.MethodGet, "/notes/{noteId}/viewer-state"},
		{"notes/thread-muting/create", http.MethodPost, "/notes/{noteId}/thread-mute"},
		{"notes/thread-muting/delete", http.MethodDelete, "/notes/{noteId}/thread-mute"},
		{"notes/timeline", http.MethodGet, "/timelines/home"},
		{"notes/translate", http.MethodPost, "/notes/{noteId}/translations"},
		{"notes/summary", http.MethodPost, "/notes/{noteId}/summaries"},

		{"notifications/flush", http.MethodDelete, "/me/notifications"},
		{"notifications/mark-all-as-read", http.MethodPost, "/me/notifications/read"},
		{"notifications/test-notification", http.MethodPost, "/me/notifications/test"},

		{"pinned-users", http.MethodGet, "/users/pinned"},

		{"renote-mute/create", http.MethodPost, "/me/renote-mutes"},
		{"renote-mute/delete", http.MethodDelete, "/me/renote-mutes/{userId}"},
		{"renote-mute/list", http.MethodGet, "/me/renote-mutes"},

		{"request-reset-password", http.MethodPost, "/accounts/password-reset-requests"},

		{"reset-password", http.MethodPost, "/accounts/password-resets"},

		{"retention", http.MethodGet, "/retention"},

		{"roles/list", http.MethodGet, "/roles"},
		{"roles/notes", http.MethodGet, "/roles/{roleId}/notes"},
		{"roles/show", http.MethodGet, "/roles/{roleId}"},
		{"roles/users", http.MethodGet, "/roles/{roleId}/users"},

		{"server-info", http.MethodGet, "/instance/server"},

		{"signin-flow", http.MethodPost, "/sessions"},

		{"signin-with-passkey", http.MethodPost, "/sessions/passkey"},

		{"signup", http.MethodPost, "/accounts"},

		{"signup-pending", http.MethodPost, "/accounts/confirmations"},

		{"stats", http.MethodGet, "/instance/stats"},

		{"sw/register", http.MethodPost, "/push/subscriptions"},
		{"sw/show-registration", http.MethodPost, "/push/subscriptions/lookup"},
		{"sw/unregister", http.MethodPost, "/push/subscriptions/unregister"},
		{"sw/update-registration", http.MethodPatch, "/push/subscriptions"},

		{"username/available", http.MethodGet, "/users/username-availability"},

		{"users", http.MethodGet, "/users"},
		{"users/achievements", http.MethodGet, "/users/by-id/{userId}/achievements"},
		{"users/featured-notes", http.MethodGet, "/users/by-id/{userId}/featured-notes"},
		{"users/followers", http.MethodGet, "/users/followers"},
		{"users/following", http.MethodGet, "/users/following"},
		{"users/get-following-users-by-birthday", http.MethodPost, "/me/following/birthdays/search"},
		{"users/notes", http.MethodGet, "/users/by-id/{userId}/notes"},
		{"users/reactions", http.MethodGet, "/users/reactions"},
		{"users/report-abuse", http.MethodPost, "/abuse-reports"},
		{"users/search", http.MethodGet, "/users/search"},
		{"users/search-by-username-and-host", http.MethodGet, "/users/search/by-address"},
		{"users/show", http.MethodPost, "/users/lookup"},
		{"users/update-memo", http.MethodPatch, "/users/by-id/{userId}/memo"},

		{"v2/admin/emoji/list", http.MethodPost, "/admin/emojis/catalog"},

		{"verify-email", http.MethodPost, "/accounts/email-verifications"},
	} {
		r.SetNativeRoute(route.name, api.NativeRoute{Method: route.method, Path: route.path})
	}
}
