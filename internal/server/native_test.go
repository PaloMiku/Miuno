/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/auth"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/endpoints"
)

func TestNativeRoutesHonorMethodsAndCredentials(t *testing.T) {
	registry := api.NewRegistry()
	endpoints.Register(registry)
	s := New(&config.Config{})
	s.RegisterAll(registry)
	handler := s.Handler()

	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/api/miuno/v1/tickets/abc", "", http.StatusForbidden},
		{"GET", "/api/miuno/v1/timelines/home", "", http.StatusUnauthorized},
		{http.MethodDelete, "/api/miuno/v1/notes/example", "", http.StatusUnauthorized},
		{"POST", "/api/miuno/v1/tickets/abc", "", http.StatusMethodNotAllowed},
		{"GET", "/api/miuno/v1/tickets/abc?i=legacy", "", http.StatusBadRequest},
		{"GET", "/api/miuno/v1/tickets/abc?ticketId=other", "", http.StatusBadRequest},
		{"GET", "/api/miuno/v1/tickets/a%2Fb", "", http.StatusBadRequest},
		{"POST", "/api/miuno/v1/tickets", `{"i":"legacy"}`, http.StatusBadRequest},
		{"POST", "/api/miuno/ticket/show", `{"ticketId":"abc"}`, http.StatusForbidden},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", w.Code, tc.status, w.Body.String())
			}
		})
	}
}

func TestNativeOpenAPIUsesResourceMethodsAndParameters(t *testing.T) {
	registry := api.NewRegistry()
	endpoints.Register(registry)
	s := New(&config.Config{})
	s.RegisterAll(registry)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/miuno/v1/openapi.json", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("OpenAPI status = %d, want 200", w.Code)
	}
	var doc struct {
		Paths map[string]map[string]struct {
			Parameters []struct {
				Name     string `json:"name"`
				In       string `json:"in"`
				Required bool   `json:"required"`
			} `json:"parameters"`
			RequestBody *struct {
				Content map[string]struct {
					Schema struct {
						Properties map[string]json.RawMessage `json:"properties"`
					} `json:"schema"`
				} `json:"content"`
			} `json:"requestBody"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, methods := range doc.Paths {
		count += len(methods)
	}
	want := 0
	for _, spec := range registry.All() {
		if spec.Native.Method != "" {
			want++
		}
	}
	if count != want {
		t.Errorf("operation count = %d, want %d", count, want)
	}
	for _, operation := range []string{"health", "audit", "jobs", "derivatives", "reconcile", "cache", "reclaim"} {
		if _, ok := doc.Paths["/api/miuno/v1/admin/drive/storage/"+operation]["post"]; !ok {
			t.Errorf("missing Drive storage operation %s", operation)
		}
	}

	update := doc.Paths["/api/miuno/v1/blog/posts/{postId}"]["patch"]
	if len(update.Parameters) != 1 || update.Parameters[0].Name != "postId" || update.Parameters[0].In != "path" || !update.Parameters[0].Required {
		t.Errorf("update path parameters = %+v", update.Parameters)
	}
	if update.RequestBody == nil {
		t.Fatal("blog update has no body")
	}
	properties := update.RequestBody.Content["application/json"].Schema.Properties
	if properties["postId"] != nil || properties["version"] == nil {
		t.Errorf("unexpected update body properties: %v", properties)
	}
	list := doc.Paths["/api/miuno/v1/blog/posts"]["get"]
	if len(list.Parameters) == 0 || list.Parameters[0].In != "query" || list.RequestBody != nil {
		t.Errorf("blog list must use query parameters: %+v", list)
	}
}

type nativeTestAuthenticator struct{}

func (nativeTestAuthenticator) Authenticate(_ context.Context, token string) (*sqlc.User, *sqlc.AccessToken, error) {
	switch token {
	case "session":
		return &sqlc.User{ID: "user"}, nil, nil
	case "application":
		return &sqlc.User{ID: "user"}, &sqlc.AccessToken{ID: "app"}, nil
	default:
		return nil, nil, auth.ErrAuthenticationFailed
	}
}

func TestNativeAndCompatibilityShareSessionPermissionsAndRateLimit(t *testing.T) {
	registry := api.NewRegistry()
	endpoints.Register(registry)
	spec, _ := registry.Lookup("miuno/ticket/show")
	spec.Limit = &api.Limit{Duration: time.Minute, Max: 2}
	spec.Handler = func(_ context.Context, req *api.Request) (any, error) {
		id, _ := req.Params.String("ticketId")
		return map[string]string{"user": req.User.ID, "ticketId": id}, nil
	}

	s := New(&config.Config{})
	authenticator := nativeTestAuthenticator{}
	s.SetAuthenticator(authenticator)
	s.Use(AuthenticateMiddleware(authenticator))
	s.Register(spec)
	handler := s.Handler()
	for _, tc := range []struct {
		method, target, body, token string
		status                      int
	}{
		{"GET", "/api/miuno/v1/tickets/abc", "", "invalid", http.StatusUnauthorized},
		{"GET", "/api/miuno/v1/tickets/abc", "", "session", http.StatusOK},
		{"POST", "/api/miuno/ticket/show", `{"i":"session","ticketId":"abc"}`, "", http.StatusOK},
		{"GET", "/api/miuno/v1/tickets/abc", "", "session", http.StatusTooManyRequests},
	} {
		r := httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		if tc.token != "" {
			r.Header.Set("Authorization", "Bearer "+tc.token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("%s %s: status = %d, want %d: %s", tc.method, tc.target, w.Code, tc.status, w.Body.String())
		}
		if tc.status == http.StatusOK && strings.TrimSpace(w.Body.String()) != `{"ticketId":"abc","user":"user"}` {
			t.Errorf("unexpected dispatch result: %s", w.Body.String())
		}
	}
}

func TestNativeRejectsApplicationTokenForSessionOnlyRoute(t *testing.T) {
	registry := api.NewRegistry()
	endpoints.Register(registry)
	s := New(&config.Config{})
	s.Use(AuthenticateMiddleware(nativeTestAuthenticator{}))
	s.RegisterAll(registry)

	r := httptest.NewRequest(http.MethodGet, "/api/miuno/v1/tickets/abc", nil)
	r.Header.Set("Authorization", "Bearer application")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)

	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "ACCESS_DENIED") {
		t.Fatalf("application token response = %d %s", w.Code, w.Body.String())
	}
}

func TestNativePublicReadCoercesQueryParameters(t *testing.T) {
	registry := api.NewRegistry()
	endpoints.Register(registry)
	spec, _ := registry.Lookup("miuno/discovery/notes")
	spec.Handler = func(_ context.Context, req *api.Request) (any, error) {
		limit, _ := req.Params.Int("limit")
		tag, _ := req.Params.String("tag")
		return map[string]any{"limit": limit, "tag": tag}, nil
	}

	s := New(&config.Config{})
	s.Register(spec)
	handler := s.Handler()

	r := httptest.NewRequest(http.MethodGet, "/api/miuno/v1/discovery/notes?limit=5&tag=tea+%26+coffee", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	var reply struct {
		Limit int    `json:"limit"`
		Tag   string `json:"tag"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.Limit != 5 || reply.Tag != "tea & coffee" {
		t.Fatalf("public read = %d %s", w.Code, w.Body.String())
	}

	r = httptest.NewRequest(http.MethodGet, "/api/miuno/v1/discovery/notes?limit=not-a-number", nil)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "INVALID_PARAM") {
		t.Fatalf("invalid query response = %d %s", w.Code, w.Body.String())
	}
}

func TestNativeUploadRequiresBearerAndKeepsMultipartFields(t *testing.T) {
	r := api.NewRegistry()
	endpoints.Register(r)
	spec, _ := r.Lookup("drive/files/create")
	spec.Handler = func(_ context.Context, req *api.Request) (any, error) {
		name, _ := req.Params.String("name")
		if req.File.Name != "photo.png" || name != "upload.png" || req.User.ID != "user" {
			t.Fatalf("upload lost metadata: %s %s %s", req.File.Name, name, req.User.ID)
		}
		return map[string]string{"id": "uploaded"}, nil
	}
	s := New(&config.Config{})
	s.Use(AuthenticateMiddleware(nativeTestAuthenticator{}))
	s.Register(spec)

	for _, tc := range []struct {
		inline bool
		status int
	}{{false, http.StatusOK}, {true, http.StatusBadRequest}} {
		req := uploadRequest(t, func(form *multipart.Writer) {
			part, err := form.CreateFormFile("file", "photo.png")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(part, "image bytes"); err != nil {
				t.Fatal(err)
			}
			if err := form.WriteField("name", "upload.png"); err != nil {
				t.Fatal(err)
			}
			if tc.inline {
				if err := form.WriteField("i", "session"); err != nil {
					t.Fatal(err)
				}
			}
		})
		req.URL.Path = "/api/miuno/v1/drive/files"
		req.Header.Set("Authorization", "Bearer session")
		reply := httptest.NewRecorder()
		s.Handler().ServeHTTP(reply, req)
		if reply.Code != tc.status {
			t.Fatalf("inline credential %t: status %d, want %d: %s", tc.inline, reply.Code, tc.status, reply.Body.String())
		}
	}
}
