/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
)

func TestRetiredMastodonRoutes(t *testing.T) {
	// The configuration still carries the retired key, and the loader keeps
	// accepting it: an old file must not stop the instance from starting.
	cfg, err := config.LoadFrom([]byte(`url: https://miuno.example
db:
  host: localhost
redis:
  host: localhost
mastodonCompatibility: true
`))
	if err != nil {
		t.Fatal(err)
	}
	handler := New(cfg).Handler()

	for _, route := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/instance"},
		{http.MethodGet, "/api/v2/instance"},
		{http.MethodGet, "/api/v1/streaming"},
		{http.MethodPost, "/api/v1/apps"},
		{http.MethodGet, "/oauth/authorize"},
		{http.MethodPost, "/oauth/decision"},
		{http.MethodPost, "/oauth/token"},
		{http.MethodPost, "/oauth/revoke"},
		{http.MethodGet, "/.well-known/oauth-authorization-server"},
	} {
		t.Run(route.path, func(t *testing.T) {
			reply := httptest.NewRecorder()
			handler.ServeHTTP(reply, httptest.NewRequest(route.method, route.path, nil))
			if reply.Code != http.StatusNotFound {
				t.Errorf("%s %s returned %d, want 404", route.method, route.path, reply.Code)
			}
		})
	}
}

func TestLoginRoutesAlongsideRetiredOAuth(t *testing.T) {
	handler := New(&config.Config{URL: "https://miuno.example"}).Handler()

	for _, route := range []struct {
		method string
		path   string
		status int
	}{
		{http.MethodGet, "/oauth/github/callback", http.StatusFound},
		{http.MethodGet, "/oauth/google/callback", http.StatusFound},
		{http.MethodPost, "/oauth/ticket", http.StatusBadRequest},
		{http.MethodPost, "/api/miauth/%20/check", http.StatusOK},
	} {
		t.Run(route.path, func(t *testing.T) {
			reply := httptest.NewRecorder()
			handler.ServeHTTP(reply, httptest.NewRequest(route.method, route.path, nil))
			if reply.Code != route.status {
				t.Errorf("%s %s returned %d, want %d", route.method, route.path, reply.Code, route.status)
			}
		})
	}
}
