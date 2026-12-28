/*
 * SPDX-FileCopyrightText: Miuno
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
		{"miuno/market/list", http.MethodGet, "/market/items"},
		{"miuno/market/publish", http.MethodPost, "/market/items"},
		{"miuno/market/download", http.MethodPost, "/market/items/{itemId}/downloads"},
		{"miuno/market/remove", http.MethodDelete, "/market/items/{itemId}"},
		{"miuno/market/moderate", http.MethodPatch, "/admin/market/items/{itemId}/state"},
		{"miuno/market/like", http.MethodPut, "/market/items/{itemId}/like"},
		{"miuno/market/favorite", http.MethodPut, "/market/items/{itemId}/favorite"},

		{"miuno/i/update-status", http.MethodPatch, "/me/status"},
		{"miuno/oauth/providers", http.MethodGet, "/oauth/providers"},
		{"miuno/oauth/url", http.MethodPost, "/oauth/authorizations"},
		{"miuno/oauth/bindings", http.MethodGet, "/me/oauth/bindings"},
		{"miuno/oauth/unbind", http.MethodDelete, "/me/oauth/bindings/{provider}"},
		{"miuno/mcp/oauth/authorization", http.MethodGet, "/mcp/oauth/authorizations/{id}"},
		{"miuno/mcp/oauth/approve", http.MethodPost, "/mcp/oauth/authorizations/{id}/approve"},
		{"miuno/mcp/oauth/deny", http.MethodPost, "/mcp/oauth/authorizations/{id}/deny"},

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
