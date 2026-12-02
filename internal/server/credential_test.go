/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// The credential an endpoint declares is enforced by the dispatcher rather
// than by its handler: an endpoint that needs a signed in account is an
// endpoint that a visitor may not call, whether or not its handler remembers
// to ask.
//
// Source: packages/backend/src/server/api/ApiCallService.ts
func TestEndpointThatNeedsCredentialRefusesVisitor(t *testing.T) {
	s := New(&config.Config{})

	called := false
	handler := s.handleEndpoint(api.Spec{
		Name:              "test/credential-gate",
		RequireCredential: true,
		Handler: func(context.Context, *api.Request) (any, error) {
			called = true
			return []any{}, nil
		},
	})

	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodPost, "/api/test/credential-gate", nil))

	if called {
		t.Fatal("the handler ran for a visitor on an endpoint that needs a credential")
	}
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}

	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("read the answer: %v", err)
	}
	if envelope.Error.Code != "CREDENTIAL_REQUIRED" {
		t.Fatalf("code = %q, want %q", envelope.Error.Code, "CREDENTIAL_REQUIRED")
	}
}

// An application token names the scopes it was granted. An endpoint that
// names no application permission is not covered by any of them, so the
// token may not reach it when the endpoint needs the account or a privilege.
// The upstream backend reads the credential and the two privileges here, and
// an endpoint of the port that declares only a privilege must not be the one
// endpoint an application can reach without a scope.
//
// Source: packages/backend/src/server/api/ApiCallService.ts
func TestApplicationWithoutAPermissionCannotReachAPrivilegedEndpoint(t *testing.T) {
	specs := []api.Spec{
		{Name: "test/moderator-without-kind", RequireModerator: true},
		{Name: "test/admin-without-kind", RequireAdmin: true},
		{Name: "test/credential-without-kind", RequireCredential: true},
	}

	for _, spec := range specs {
		t.Run(spec.Name, func(t *testing.T) {
			err := checkAppPermission(spec, &api.User{
				ID:            "user",
				IsApplication: true,
				Permissions:   []string{"read:notes"},
			})
			if err == nil {
				t.Fatalf("%q took an application token that holds no permission of it", spec.Name)
			}
		})
	}
}

// A public endpoint names no permission and needs no account, so an
// application token reaches it without a scope.
func TestApplicationWithoutAPermissionReachesAPublicEndpoint(t *testing.T) {
	err := checkAppPermission(api.Spec{Name: "test/public"}, &api.User{
		ID:            "user",
		IsApplication: true,
		Permissions:   []string{"read:notes"},
	})
	if err != nil {
		t.Fatalf("a public endpoint refused an application token: %v", err)
	}
}
