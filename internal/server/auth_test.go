/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuthenticateMiddlewareReadsBearerOnlyOnAPIPaths(t *testing.T) {
	for _, tc := range []struct {
		name      string
		path      string
		token     string
		status    int
		userID    string
		challenge bool
	}{
		{"manifest ignores stale token", "/manifest.json", "invalid", http.StatusNoContent, "", false},
		{"instance document ignores stale token", "/api.json", "invalid", http.StatusNoContent, "", false},
		{"api documentation ignores stale token", "/api-doc", "invalid", http.StatusNoContent, "", false},
		{"page ignores stale token", "/users/alice", "invalid", http.StatusNoContent, "", false},
		{"api root rejects invalid token", "/api", "invalid", http.StatusUnauthorized, "", true},
		{"legacy endpoint rejects invalid token", "/api/miuno/ticket/show", "invalid", http.StatusUnauthorized, "", true},
		{"native endpoint rejects invalid token", "/api/miuno/v1/tickets/abc", "invalid", http.StatusUnauthorized, "", true},
		{"api root resolves valid token", "/api", "session", http.StatusNoContent, "user", false},
		{"native endpoint resolves valid token", "/api/miuno/v1/tickets/abc", "session", http.StatusNoContent, "user", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var (
				reached bool
				userID  string
			)
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reached = true
				if user := UserFromContext(r.Context()); user != nil {
					userID = user.ID
				}
				w.WriteHeader(http.StatusNoContent)
			})
			handler := AuthenticateMiddleware(nativeTestAuthenticator{})(next)

			r := httptest.NewRequest(http.MethodGet, tc.path, nil)
			r.Header.Set("Authorization", "Bearer "+tc.token)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)

			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", w.Code, tc.status, w.Body.String())
			}
			if reached != (tc.status == http.StatusNoContent) {
				t.Errorf("downstream reached = %v, want %v", reached, tc.status == http.StatusNoContent)
			}
			if userID != tc.userID {
				t.Errorf("user = %q, want %q", userID, tc.userID)
			}
			if got := w.Header().Get("WWW-Authenticate") != ""; got != tc.challenge {
				t.Errorf("WWW-Authenticate present = %v, want %v", got, tc.challenge)
			}
		})
	}
}

func TestIsAPIPath(t *testing.T) {
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"/api", true},
		{"/api/", true},
		{"/api/miuno/v1/tickets", true},
		{"/apix", false},
		{"/manifest.json", false},
		{"/api.json", false},
		{"/api-doc", false},
		{"/users/alice", false},
	} {
		if got := isAPIPath(tc.path); got != tc.want {
			t.Errorf("isAPIPath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}
