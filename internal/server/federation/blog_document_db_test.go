//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/blog"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
)

type blogTestMux struct{ *http.ServeMux }

func (m blogTestMux) HandleFunc(pattern string, handler http.HandlerFunc) {
	m.ServeMux.HandleFunc(pattern, handler)
}

func TestOutboxSinceCursorSeesNewlyPublishedOlderDraft(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(ctx, sqlFixturedocumentsdbtestTestTheOutboxWalksForwardFromTheSinceIdentifier01); err != nil {
		t.Fatal(err)
	}
	meta.Forget()
	t.Cleanup(meta.Forget)
	author := anAccount(t, ctx, pool, "older-draft", "")
	blogs := blog.NewService(pool, sqlc.New(pool))
	post, err := blogs.Create(ctx, author.ID, blog.CreateOptions{Title: "Draft", Content: "<p>body</p>"})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	cursor := mid.AID(time.Now())
	time.Sleep(5 * time.Millisecond)
	if _, err := blogs.Publish(ctx, author.ID, post.ID); err != nil {
		t.Fatal(err)
	}
	svc := New(Options{Pool: func() *db.Pool { return pool }, Config: &config.Config{URL: "https://miuno.example", Host: "miuno.example"}})
	svc.SetDeps(&api.Deps{Pool: pool, Queries: sqlc.New(pool), Blog: blogs})
	req := httptest.NewRequest(http.MethodGet, "/users/"+author.ID+"/outbox?page=true&since_id="+cursor, nil)
	req.SetPathValue("user", author.ID)
	recorder := httptest.NewRecorder()
	svc.serveOutbox(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("outbox returned %d: %s", recorder.Code, recorder.Body.String())
	}
	var page struct {
		OrderedItems []json.RawMessage `json:"orderedItems"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.OrderedItems) != 1 {
		t.Fatalf("since cursor missed newly published draft: %s", recorder.Body.String())
	}
}

func TestPublishedBlogArticleHasAFederatedDocument(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(ctx, sqlFixturedocumentsdbtestTestTheOutboxWalksForwardFromTheSinceIdentifier01); err != nil {
		t.Fatal(err)
	}
	meta.Forget()
	t.Cleanup(meta.Forget)
	author := anAccount(t, ctx, pool, "blog-writer", "")
	blogs := blog.NewService(pool, sqlc.New(pool))
	post, err := blogs.Create(ctx, author.ID, blog.CreateOptions{
		Title: "An article", Content: `<p>Read <a href="/about">more</a><img src="/files/picture"></p>`,
		Visibility: blog.VisibilityUnlisted, Tags: []string{"golang"},
	})
	if err != nil {
		t.Fatal(err)
	}
	post, err = blogs.Publish(ctx, author.ID, post.ID)
	if err != nil {
		t.Fatal(err)
	}
	path := "/ap/blog/" + post.ID + "/" + strconv.FormatInt(post.PublishedAt.UnixMicro(), 10)
	svc := New(Options{Pool: func() *db.Pool { return pool }, Config: &config.Config{URL: "https://miuno.example", Host: "miuno.example"}})
	svc.SetDeps(&api.Deps{Blog: blogs})
	mux := blogTestMux{http.NewServeMux()}
	svc.Register(mux)

	get := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		return recorder
	}
	response := get(path)
	if response.Code != http.StatusOK {
		t.Fatalf("article document returned %d: %s", response.Code, response.Body.String())
	}
	var document struct {
		ID           string   `json:"id"`
		Type         string   `json:"type"`
		AttributedTo string   `json:"attributedTo"`
		URL          string   `json:"url"`
		Name         string   `json:"name"`
		Content      string   `json:"content"`
		To           []string `json:"to"`
		CC           []string `json:"cc"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	if document.ID != "https://miuno.example"+path || document.Type != "Article" ||
		document.AttributedTo != "https://miuno.example/users/"+author.ID ||
		document.URL != "https://miuno.example/labs/blog/post/"+post.Slug || document.Name != "An article" {
		t.Fatalf("unexpected article: %+v", document)
	}
	if len(document.To) != 1 || document.To[0] != document.AttributedTo+"/followers" ||
		len(document.CC) != 1 || document.CC[0] != activitypub.PublicCollection {
		t.Fatalf("unlisted audience: to=%v cc=%v", document.To, document.CC)
	}
	if !strings.Contains(document.Content, `href="https://miuno.example/about"`) ||
		!strings.Contains(document.Content, `src="https://miuno.example/files/picture"`) {
		t.Fatalf("article contains unresolved local URLs: %s", document.Content)
	}
	if err := sqlc.New(pool).UserSuspend(ctx, author.ID); err != nil {
		t.Fatal(err)
	}
	if response = get(path); response.Code != http.StatusNotFound {
		t.Fatalf("article of suspended author returned %d", response.Code)
	}
	if err := sqlc.New(pool).UserUnsuspend(ctx, author.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := blogs.Unpublish(ctx, author.ID, post.ID); err != nil {
		t.Fatal(err)
	}
	if response = get(path); response.Code != http.StatusNotFound {
		t.Fatalf("unpublished article returned %d", response.Code)
	}
}

func TestAuthorOutboxIncludesOnlyListedBlogArticles(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(ctx, sqlFixturedocumentsdbtestTestTheOutboxWalksForwardFromTheSinceIdentifier01); err != nil {
		t.Fatal(err)
	}
	meta.Forget()
	t.Cleanup(meta.Forget)
	author := anAccount(t, ctx, pool, "outbox-blog", "")
	blogs := blog.NewService(pool, sqlc.New(pool))
	makePost := func(title, visibility string, publish bool) *blog.Post {
		t.Helper()
		post, err := blogs.Create(ctx, author.ID, blog.CreateOptions{Title: title, Content: "<p>body</p>", Visibility: visibility})
		if err != nil {
			t.Fatal(err)
		}
		if publish {
			post, err = blogs.Publish(ctx, author.ID, post.ID)
			if err != nil {
				t.Fatal(err)
			}
		}
		return post
	}
	listed := makePost("Listed", blog.VisibilityPublic, true)
	makePost("Unlisted", blog.VisibilityUnlisted, true)
	makePost("Draft", blog.VisibilityPublic, false)
	svc := New(Options{Pool: func() *db.Pool { return pool }, Config: &config.Config{URL: "https://miuno.example", Host: "miuno.example"}})
	svc.SetDeps(&api.Deps{Pool: pool, Queries: sqlc.New(pool), Blog: blogs})
	req := httptest.NewRequest(http.MethodGet, "/users/"+author.ID+"/outbox?page=true", nil)
	req.SetPathValue("user", author.ID)
	recorder := httptest.NewRecorder()
	svc.serveOutbox(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("outbox returned %d: %s", recorder.Code, recorder.Body.String())
	}
	var result struct {
		OrderedItems []struct {
			Type   string `json:"type"`
			Object struct {
				Type string `json:"type"`
				ID   string `json:"id"`
			} `json:"object"`
		} `json:"orderedItems"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.OrderedItems) != 1 || result.OrderedItems[0].Type != "Create" ||
		result.OrderedItems[0].Object.Type != "Article" || !strings.Contains(result.OrderedItems[0].Object.ID, "/ap/blog/"+listed.ID+"/") {
		t.Fatalf("unexpected outbox items: %+v", result.OrderedItems)
	}
	if err := sqlc.New(pool).UserSuspend(ctx, author.ID); err != nil {
		t.Fatal(err)
	}
	recorder = httptest.NewRecorder()
	svc.serveOutbox(recorder, req)
	if strings.Contains(recorder.Body.String(), `"type":"Article"`) {
		t.Fatalf("outbox exposed a suspended author's article: %s", recorder.Body.String())
	}
}
