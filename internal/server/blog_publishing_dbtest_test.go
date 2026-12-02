//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/blog"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

func TestBlogAuthorOffersAtomForPublicArticles(t *testing.T) {
	handler, posts, pool := blogPublishingServer(t)
	writer := blogPublishingAuthor(t, pool, "writer")
	other := blogPublishingAuthor(t, pool, "other")
	post := blogPublishingPost(t, posts, writer, "Public & listed", blog.VisibilityPublic, true)
	blogPublishingPost(t, posts, writer, "Unlisted", blog.VisibilityUnlisted, true)
	blogPublishingPost(t, posts, writer, "Only a draft", blog.VisibilityPublic, false)
	archived := blogPublishingPost(t, posts, writer, "Archived", blog.VisibilityPublic, true)
	if _, err := posts.Archive(t.Context(), writer, archived.ID); err != nil {
		t.Fatal(err)
	}
	blogPublishingPost(t, posts, other, "Other author", blog.VisibilityPublic, true)

	page := getBlogPage(handler, "/labs/blog/author/writer?tag=go")
	const feedURL = "https://miuno.example/labs/blog/author/writer/feed.atom"
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `<link rel="alternate" type="application/atom+xml" href="`+feedURL+`">`) {
		t.Fatalf("author page status = %d, missing Atom discovery link", page.Code)
	}

	feed := getBlogPage(handler, "/labs/blog/author/WRITER/feed.atom")
	if feed.Code != http.StatusOK || feed.Header().Get("Content-Type") != "application/atom+xml; charset=utf-8" {
		t.Fatalf("feed status = %d, Content-Type = %q", feed.Code, feed.Header().Get("Content-Type"))
	}
	var document struct {
		XMLName xml.Name
		ID      string    `xml:"id"`
		Updated time.Time `xml:"updated"`
		Author  string    `xml:"author>name"`
		Entries []struct {
			ID      string    `xml:"id"`
			Title   string    `xml:"title"`
			Summary string    `xml:"summary"`
			Updated time.Time `xml:"updated"`
			Links   []struct {
				Href string `xml:"href,attr"`
			} `xml:"link"`
		} `xml:"entry"`
	}
	if err := xml.Unmarshal(feed.Body.Bytes(), &document); err != nil {
		t.Fatalf("invalid Atom XML: %v", err)
	}
	if document.XMLName != (xml.Name{Space: "http://www.w3.org/2005/Atom", Local: "feed"}) || document.ID != feedURL || document.Author != "writer" {
		t.Fatalf("incorrect Atom feed identity: %+v", document)
	}
	if len(document.Entries) != 1 {
		t.Fatalf("expected only the author's public post, got %+v", document.Entries)
	}
	entry := document.Entries[0]
	postURL := "https://miuno.example/labs/blog/post/" + post.Slug
	if entry.ID != postURL || len(entry.Links) != 1 || entry.Links[0].Href != postURL ||
		entry.Title != "Public & listed" || entry.Summary != "A & B summary" ||
		!entry.Updated.Equal(post.UpdatedAt) || !document.Updated.Equal(post.UpdatedAt) {
		t.Fatalf("incorrect Atom entry: %+v", entry)
	}

	missing := getBlogPage(handler, "/labs/blog/author/missing/feed.atom")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("unknown author's feed status = %d, want 404", missing.Code)
	}
}

func TestBlogShareMetadataUsesOnlyPublicArticles(t *testing.T) {
	handler, posts, pool := blogPublishingServer(t)
	writer := blogPublishingAuthor(t, pool, "writer")
	post := blogPublishingPost(t, posts, writer, `An "article" & its cover`, blog.VisibilityPublic, true)
	page := getBlogPage(handler, "/labs/blog/post/"+post.Slug+"?ref=share")
	postURL := "https://miuno.example/labs/blog/post/" + post.Slug
	for _, want := range []string{
		`<link rel="canonical" href="` + postURL + `">`,
		`<meta property="og:type" content="article">`,
		`<meta property="og:url" content="` + postURL + `">`,
		`<meta property="og:title" content="An &#34;article&#34; &amp; its cover">`,
		`<meta property="og:description" content="A &amp; B summary">`,
		`<meta property="og:image" content="https://miuno.example/files/cover.png">`,
		`<meta name="twitter:card" content="summary_large_image">`,
		`"@type":"BlogPosting"`,
		`<noscript><p>A &amp; B summary</p></noscript>`,
	} {
		if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), want) {
			t.Errorf("article status = %d, missing %s", page.Code, want)
		}
	}

	for _, tc := range []struct {
		name       string
		visibility string
		publish    bool
	}{
		{"Hidden from listings", blog.VisibilityUnlisted, true},
		{"Private draft", blog.VisibilityPublic, false},
	} {
		post := blogPublishingPost(t, posts, writer, tc.name, tc.visibility, tc.publish)
		page := getBlogPage(handler, "/labs/blog/post/"+post.Slug)
		body := page.Body.String()
		if page.Code != http.StatusOK || !strings.Contains(body, `<meta name="robots" content="noindex"`) ||
			strings.Contains(body, tc.name) || strings.Contains(body, "A &amp; B summary") {
			t.Errorf("page for %q served article data or lost its SPA shell, status = %d", tc.name, page.Code)
		}
	}
}

func blogPublishingServer(t *testing.T) (http.Handler, *blog.Service, *db.Pool) {
	t.Helper()
	pool := dbtest.Pool(t)
	meta.Forget()
	t.Cleanup(meta.Forget)
	cfg := &config.Config{URL: "https://miuno.example", Host: "miuno.example"}
	queries := sqlc.New(pool)
	posts := blog.NewService(pool, queries)
	server := New(cfg)
	server.SetDeps(&api.Deps{
		Pool: pool, Queries: queries, Blog: posts,
		Meta: meta.NewService(pool, queries, cfg), Users: user.NewService(pool, queries, cfg),
	})
	return server.Handler(), posts, pool
}

func blogPublishingAuthor(t *testing.T, pool *db.Pool, username string) string {
	t.Helper()
	id := mid.AID(time.Now())
	if err := sqlc.New(pool).SignupUserCreate(t.Context(), sqlc.SignupUserCreateParams{
		ID: id, Username: username, UsernameLower: username,
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func blogPublishingPost(t *testing.T, service *blog.Service, authorID, title, visibility string, publish bool) *blog.Post {
	t.Helper()
	post, err := service.Create(t.Context(), authorID, blog.CreateOptions{
		Title: title, Summary: "A & B summary", Content: "<p>Full article body</p>",
		CoverURL: "/files/cover.png", Visibility: visibility,
	})
	if err != nil {
		t.Fatal(err)
	}
	if publish {
		post, err = service.Publish(t.Context(), authorID, post.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	return post
}

func getBlogPage(handler http.Handler, path string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	return response
}
