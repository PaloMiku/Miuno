/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"net/http"

	"github.com/PaloMiku/miuno/internal/server/api"
)

func registerNativeRoutes(r *api.Registry) {
	for _, route := range []struct {
		name, method, path string
	}{
		{"miuno/blog/post/list", http.MethodGet, "/blog/posts"},
		{"miuno/blog/post/create", http.MethodPost, "/blog/posts"},
		{"miuno/blog/post/show", http.MethodGet, "/blog/posts/lookup"},
		{"miuno/blog/post/mine", http.MethodGet, "/me/blog/posts"},
		{"miuno/blog/post/update", http.MethodPatch, "/blog/posts/{postId}"},
		{"miuno/blog/post/delete", http.MethodDelete, "/blog/posts/{postId}"},
		{"miuno/blog/post/publish", http.MethodPost, "/blog/posts/{postId}/publish"},
		{"miuno/blog/post/unpublish", http.MethodPost, "/blog/posts/{postId}/unpublish"},
		{"miuno/blog/post/archive", http.MethodPost, "/blog/posts/{postId}/archive"},
		{"miuno/blog/post/pin", http.MethodPut, "/blog/posts/{postId}/pin"},
		{"miuno/blog/author", http.MethodGet, "/blog/authors/lookup"},
		{"miuno/blog/tags", http.MethodGet, "/blog/tags"},

		{"miuno/ticket/list", http.MethodGet, "/tickets"},
		{"miuno/ticket/create", http.MethodPost, "/tickets"},
		{"miuno/ticket/show", http.MethodGet, "/tickets/{ticketId}"},
		{"miuno/ticket/delete", http.MethodDelete, "/tickets/{ticketId}"},
		{"miuno/ticket/reply", http.MethodPost, "/tickets/{ticketId}/messages"},
		{"miuno/ticket/close", http.MethodPatch, "/tickets/{ticketId}/state"},
		{"miuno/ticket/priority", http.MethodPatch, "/tickets/{ticketId}/priority"},
		{"miuno/ticket/attach", http.MethodPost, "/tickets/{ticketId}/attachments"},
		{"miuno/ticket/detach", http.MethodDelete, "/tickets/{ticketId}/attachments/{fileId}"},

		{"miuno/market/list", http.MethodGet, "/market/items"},
		{"miuno/market/publish", http.MethodPost, "/market/items"},
		{"miuno/market/download", http.MethodPost, "/market/items/{itemId}/downloads"},
		{"miuno/market/remove", http.MethodDelete, "/market/items/{itemId}"},
		{"miuno/market/moderate", http.MethodPatch, "/admin/market/items/{itemId}/state"},
		{"miuno/market/like", http.MethodPut, "/market/items/{itemId}/like"},
		{"miuno/market/favorite", http.MethodPut, "/market/items/{itemId}/favorite"},

		{"miuno/discovery/notes", http.MethodGet, "/discovery/notes"},
		{"miuno/i/update-status", http.MethodPatch, "/me/status"},
		{"miuno/oauth/url", http.MethodPost, "/oauth/authorizations"},
		{"miuno/oauth/bindings", http.MethodGet, "/me/oauth/bindings"},
		{"miuno/oauth/unbind", http.MethodDelete, "/me/oauth/bindings/{provider}"},

		{"admin/signup-approval/list", http.MethodGet, "/admin/signup-requests"},
		{"admin/signup-approval/approve", http.MethodPost, "/admin/signup-requests/approve"},
		{"admin/signup-approval/reject", http.MethodPost, "/admin/signup-requests/reject"},
		{"admin/federation/list-gone-suspended", http.MethodGet, "/admin/federation/gone-instances"},
		{"admin/federation/unsuspend-gone", http.MethodPost, "/admin/federation/gone-instances/{host}/unsuspend"},
	} {
		r.SetNativeRoute(route.name, api.NativeRoute{Method: route.method, Path: route.path})
	}
	registerNativeClientRoutes(r)
	registerNativeExtendedRoutes(r)
}
