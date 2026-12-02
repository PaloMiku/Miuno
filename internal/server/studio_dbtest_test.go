//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/auth"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/studio"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/endpoints"
)

func TestStudioNativePublicationProtocol(t *testing.T) {
	ctx := t.Context()
	pool := dbtest.Pool(t)
	meta.Forget()
	t.Cleanup(meta.Forget)
	queries := sqlc.New(pool)
	authorToken := strings.Repeat("a", auth.NativeTokenLength)
	otherToken := strings.Repeat("b", auth.NativeTokenLength)
	const (
		docs   = "/api/miuno/v1/studio/documents"
		public = "/api/miuno/v1/studio/publications/"
	)
	_, err := pool.Exec(ctx, `
		INSERT INTO "user" (id, username, "usernameLower", token)
		VALUES ('author', 'author', 'author', $1), ('reader', 'reader', 'reader', $2)
	`, authorToken, otherToken)
	if err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{}
	server := New(cfg)
	authenticator := auth.New(queries)
	server.SetAuthenticator(authenticator)
	server.Use(AuthenticateMiddleware(authenticator))
	server.SetDeps(&api.Deps{Pool: pool, Queries: queries, Users: user.NewService(pool, queries, cfg), Studio: studio.NewService(pool, queries)})
	registry := api.NewRegistry()
	endpoints.Register(registry)
	server.RegisterAll(registry)
	handler := server.Handler()

	send := func(method, path, token, body string, want int, code string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != want || (code != "" && !strings.Contains(response.Body.String(), `"code":"`+code+`"`)) {
			t.Fatalf("%s %s = %d %s, want %d %s", method, path, response.Code, response.Body.String(), want, code)
		}
		return response
	}

	send("GET", docs, "", "", http.StatusForbidden, "ACCESS_DENIED")
	send("POST", docs, authorToken, `{"requestId":"x","authorId":"reader","body":""}`, 400, "INVALID_PARAM")
	send("POST", docs, authorToken, `{"requestId":"x","bodyFormat":"html","body":""}`, 400, "INVALID_PARAM")
	send("POST", docs, authorToken, `{"requestId":"x","body":"`+strings.Repeat("界", 22000)+`"}`, 400, "INVALID_PARAM")
	send("POST", docs, authorToken, `{"requestId":"x","body":"`+strings.Repeat("a", maxBodySize)+`"}`, 400, "INVALID_PARAM")
	create := send("POST", docs, authorToken, `{"requestId":"create","title":"Visible","body":"published body"}`, 200, "")
	var receipt studio.WriteResult
	if err := json.Unmarshal(create.Body.Bytes(), &receipt); err != nil || receipt.Version != 1 || receipt.ContentID == "" {
		t.Fatalf("create receipt %s: %v", create.Body.String(), err)
	}
	id := receipt.ContentID
	revision := receipt.DraftRevisionID
	send("GET", docs+"/"+id, "", "", 403, "ACCESS_DENIED")
	wrongOwner := send("GET", docs+"/"+id, otherToken, "", 404, "STUDIO_CONTENT_NOT_FOUND")
	unknown := send("GET", docs+"/missing", otherToken, "", 404, "STUDIO_CONTENT_NOT_FOUND")
	send("GET", docs+"/%00", otherToken, "", 404, "STUDIO_CONTENT_NOT_FOUND")
	send("GET", public+"%00", "", "", 404, "STUDIO_CONTENT_NOT_FOUND")
	if wrongOwner.Body.String() != unknown.Body.String() {
		t.Fatal("unauthorized workspace can be distinguished from a missing workspace")
	}
	send("GET", public+id, "", "", 404, "STUDIO_CONTENT_NOT_FOUND")
	send("GET", strings.TrimSuffix(public, "/"), "", "", 404, "")

	workspace := func() map[string]any {
		t.Helper()
		response := send("GET", docs+"/"+id, authorToken, "", 200, "")
		var result map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if _, ok := result["publishedRevisionId"]; !ok {
			t.Fatalf("workspace lacks publishedRevisionId: %s", response.Body.String())
		}
		return result
	}
	if result := workspace(); result["publishedRevisionId"] != nil {
		t.Fatalf("unpublished workspace: %v", result)
	}

	compat := send("POST", "/api/miuno/studio/documents/show", "", `{"id":"`+id+`","i":"`+authorToken+`"}`, 200, "")
	if !strings.Contains(compat.Body.String(), `"body":"published body"`) {
		t.Fatalf("compat workspace: %s", compat.Body.String())
	}
	send("GET", docs+"/"+id+"?i="+authorToken, "", "", 400, "INVALID_PARAM")
	send("POST", docs+"/"+id+"/publish", authorToken, `{"requestId":"pub","expectedVersion":"1","draftRevisionId":"invalid"}`, 400, "INVALID_PARAM")
	sendPublish := func() *httptest.ResponseRecorder {
		return send("POST", docs+"/"+id+"/publish", authorToken,
			`{"requestId":"pub","expectedVersion":"1","draftRevisionId":"`+revision+`"}`, 200, "")
	}
	pub := sendPublish()
	if err := json.Unmarshal(pub.Body.Bytes(), &receipt); err != nil || receipt.ActivePublicationID == nil || receipt.Version != 2 {
		t.Fatalf("publish receipt %s: %v", pub.Body.String(), err)
	}
	send("PATCH", docs+"/"+id, authorToken, `{"requestId":"next","expectedVersion":2,"body":"invalid version type"}`, 400, "INVALID_PARAM")
	send("PATCH", docs+"/"+id, authorToken, `{"requestId":"next","expectedVersion":"2","body":"secret next draft"}`, 200, "")
	send("PATCH", docs+"/"+id, authorToken, `{"requestId":"next","expectedVersion":"2","body":"different request"}`, 409, "STUDIO_REQUEST_CONFLICT")
	send("PATCH", docs+"/"+id, authorToken, `{"requestId":"stale","expectedVersion":"2","body":""}`, 409, "VERSION_CONFLICT")
	if result := workspace(); result["publishedRevisionId"] != revision || result["draftRevisionId"] == revision {
		t.Fatalf("saved workspace lost its published revision: %v", result)
	}
	compat = send("POST", "/api/miuno/studio/documents/show", "", `{"id":"`+id+`","i":"`+authorToken+`"}`, 200, "")
	if !strings.Contains(compat.Body.String(), `"publishedRevisionId":"`+revision+`"`) {
		t.Fatalf("compat workspace: %s", compat.Body.String())
	}
	if replay := sendPublish(); replay.Body.String() != pub.Body.String() {
		t.Fatal("a replay did not return the original publish response")
	}
	response := send("GET", public+id, "", "", 200, "")
	if response.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(response.Body.String(), `"body":"published body"`) ||
		strings.Contains(response.Body.String(), "secret next draft") ||
		strings.Contains(response.Body.String(), `"draftRevisionId"`) ||
		strings.Contains(response.Body.String(), `"publishedRevisionId"`) ||
		strings.Contains(response.Body.String(), `"version"`) {
		t.Fatalf("public response leaked draft state or allowed caching: %s", response.Body.String())
	}

	second := send("POST", docs, authorToken, `{"requestId":"second","body":"another"}`, 200, "")
	page := send("GET", docs+"?limit=1", authorToken, "", 200, "")
	var list studio.WorkspacePage
	if err := json.Unmarshal(page.Body.Bytes(), &list); err != nil || len(list.Items) != 1 ||
		list.NextCursor == nil || !strings.Contains(second.Body.String(), list.Items[0].ContentID) {
		t.Fatalf("first page: %s, decode error %v", page.Body.String(), err)
	}
	last := send("GET", docs+"?limit=1&cursor="+*list.NextCursor, authorToken, "", 200, "")
	if !strings.Contains(last.Body.String(), id) || strings.Contains(last.Body.String(), "secret next draft") {
		t.Fatalf("last page: %s", last.Body.String())
	}
	send("GET", docs+"?cursor=bad", authorToken, "", 400, "INVALID_PARAM")
	empty := send("GET", docs, otherToken, "", 200, "")
	if empty.Body.String() != "{\"items\":[],\"nextCursor\":null}\n" {
		t.Fatalf("other owner's list: %s", empty.Body.String())
	}

	if _, err := pool.Exec(ctx, `UPDATE meta SET "ugcVisibilityForVisitor" = 'none'`); err != nil {
		t.Fatal(err)
	}
	meta.Forget()
	send("GET", public+id, "", "", 404, "STUDIO_CONTENT_NOT_FOUND")
	send("GET", public+id, otherToken, "", 200, "")
	send("POST", docs+"/"+id+"/withdraw", otherToken, `{"requestId":"withdraw","expectedVersion":"3"}`, 404, "STUDIO_CONTENT_NOT_FOUND")
	send("POST", docs+"/"+id+"/withdraw", authorToken, `{"requestId":"withdraw","expectedVersion":"3"}`, 200, "")
	if result := workspace(); result["publishedRevisionId"] != nil || result["activePublicationId"] != nil {
		t.Fatalf("withdrawn workspace: %v", result)
	}
	if _, err := pool.Exec(ctx, `UPDATE meta SET "ugcVisibilityForVisitor" = 'local'`); err != nil {
		t.Fatal(err)
	}
	meta.Forget()
	send("GET", public+id, "", "", 404, "STUDIO_CONTENT_NOT_FOUND")
	send("GET", public+*receipt.ActivePublicationID, "", "", 404, "STUDIO_CONTENT_NOT_FOUND")
}
