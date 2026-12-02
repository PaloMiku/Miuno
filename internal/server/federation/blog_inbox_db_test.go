//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	_ "embed"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/blog"
	"github.com/PaloMiku/miuno/internal/core/hashtag"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
)

//go:embed testdata/sql/blog_inbox_db_test/follow.sql
var blogFollowSQL string

type blogObjectResolver struct{}

func (blogObjectResolver) Resolve(_ context.Context, value activitypub.APObject) (activitypub.IObject, error) {
	return value.(map[string]any), nil
}

func TestRemoteArticleCreateAndDeleteBeforeCreate(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	cfg := &config.Config{URL: "https://miuno.example", Host: "miuno.example"}
	remote := anAccount(t, ctx, pool, "writer", "remote.example")
	reader := anAccount(t, ctx, pool, "reader", "")
	if _, err := pool.Exec(ctx, blogFollowSQL, mid.AID(time.Now()), reader.ID, remote.ID); err != nil {
		t.Fatal(err)
	}
	blogs := blog.NewService(pool, sqlc.New(pool))
	resolver := blogObjectResolver{}
	audience := &activitypub.AudienceService{}
	deps := &api.Deps{Blog: blogs, Hashtags: hashtag.NewService(pool, sqlc.New(pool), cfg)}
	actions := &inboxActions{
		pool: pool, cfg: cfg, deps: deps, audience: audience,
		accounts: user.NewService(pool, sqlc.New(pool), cfg), notes: note.NewService(pool, sqlc.New(pool), cfg),
		apNotes: &activitypub.NoteService{Host: cfg.Host, Resolver: resolver, Audience: audience,
			Notes: &activitypub.SQLNoteStore{Pool: pool, Queries: sqlc.New(pool), Config: cfg}, MFM: activitypub.MfmFromHTMLService{}},
	}
	inbox := &activitypub.InboxService{InstanceURL: cfg.URL, Host: cfg.Host, Actions: actions}
	actor := &activitypub.RemoteAccount{ID: remote.ID, Host: "remote.example", URI: *remote.URI}
	create := func(uri string) (string, error) {
		return inbox.PerformActivity(ctx, actor, activitypub.IObject{
			"id": uri + "/activity", "type": "Create", "actor": actor.URI,
			"to": []any{activitypub.PublicCollection}, "cc": []any{},
			"object": map[string]any{"id": uri, "type": "Article", "attributedTo": actor.URI,
				"url": uri, "name": "Federated title", "content": "<p>article body</p>",
				"published": time.Now().UTC().Format(time.RFC3339)},
		}, resolver)
	}
	uri := "https://remote.example/articles/new"
	if answer, err := create(uri); err != nil {
		t.Fatalf("create article: %s: %v", answer, err)
	}
	posts, err := blogs.ListFollowing(ctx, reader.ID, blog.ListOptions{})
	if err != nil || len(posts) != 1 || posts[0].Title != "Federated title" {
		t.Fatalf("following feed = %+v, error = %v", posts, err)
	}
	if answer, err := create(uri); err != nil {
		t.Fatalf("replay create: %s: %v", answer, err)
	}
	posts, err = blogs.ListFollowing(ctx, reader.ID, blog.ListOptions{})
	if err != nil || len(posts) != 1 {
		t.Fatalf("replayed create duplicated the article: %+v, %v", posts, err)
	}

	deletedURI := "https://remote.example/articles/deleted-first"
	if _, err := inbox.PerformActivity(ctx, actor, activitypub.IObject{
		"id": deletedURI + "/delete", "type": "Delete", "actor": actor.URI,
		"object": map[string]any{"id": deletedURI, "type": "Tombstone", "formerType": "Article"},
	}, resolver); err != nil {
		t.Fatal(err)
	}
	if answer, err := create(deletedURI); err != nil {
		t.Fatalf("create after earlier delete: %s: %v", answer, err)
	}
	if stored, err := actions.noteOf(ctx, deletedURI); err != nil || stored != nil {
		t.Fatalf("delete-before-create was not retained: %+v, %v", stored, err)
	}
}

func (blogObjectResolver) ResolveCollection(context.Context, activitypub.APObject) (activitypub.ICollection, error) {
	return nil, nil
}

func TestRemoteArticleChangesRespectAudienceAndAuthor(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	cfg := &config.Config{URL: "https://miuno.example", Host: "miuno.example"}
	bob := anAccount(t, ctx, pool, "bob", "remote.example")
	alice := anAccount(t, ctx, pool, "alice", "")
	if _, err := pool.Exec(ctx, blogFollowSQL, mid.AID(time.Now()), alice.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	uri := "https://remote.example/articles/1"
	old := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	if _, err := pool.Exec(ctx, sqlFixtureinboxnotedbtestTestTheStaleChangeOfANoteOfAnotherInstanceIsLeftAlone01,
		mid.AID(old), bob.ID, "old", uri, "remote.example", old); err != nil {
		t.Fatal(err)
	}
	blogs := blog.NewService(pool, sqlc.New(pool))
	actions := &inboxActions{notes: note.NewService(pool, sqlc.New(pool), cfg), deps: &api.Deps{Blog: blogs},
		audience: &activitypub.AudienceService{}, pool: pool, cfg: cfg}
	inbox := &activitypub.InboxService{InstanceURL: cfg.URL, Host: cfg.Host, Actions: actions}
	actor := &activitypub.RemoteAccount{ID: bob.ID, Host: "remote.example", URI: *bob.URI}
	resolver := blogObjectResolver{}

	change := func(kind string, when time.Time, audience []any) (string, error) {
		object := map[string]any{"id": uri, "type": "Article", "attributedTo": actor.URI,
			"url": "https://remote.example/read/1", "name": "Remote title",
			"content": "<p>safe</p><script>bad()</script>", "published": old.Format(time.RFC3339),
			"updated": when.Format(time.RFC3339), "to": audience, "cc": []any{}}
		return inbox.PerformActivity(ctx, actor, activitypub.IObject{
			"id":   "https://remote.example/activities/" + kind + when.Format("150405"),
			"type": kind, "actor": actor.URI, "object": object,
		}, resolver)
	}
	if answer, err := change("Update", old.Add(10*time.Minute), []any{activitypub.PublicCollection}); err != nil {
		t.Fatalf("public update: %s: %v", answer, err)
	}
	posts, err := blogs.ListFollowing(ctx, alice.ID, blog.ListOptions{})
	if err != nil || len(posts) != 1 || posts[0].Title != "Remote title" {
		t.Fatalf("following feed = %+v, error = %v", posts, err)
	}
	stored, err := blogs.FindVisibleByID(ctx, posts[0].ID, "")
	if err != nil || stored.Content != "<p>safe</p>" {
		t.Fatalf("remote body = %+v, error = %v", stored, err)
	}
	if answer, err := change("Update", old.Add(20*time.Minute), []any{actor.URI + "/followers"}); err != nil {
		t.Fatalf("private update: %s: %v", answer, err)
	}
	if _, err := blogs.FindVisibleByID(ctx, posts[0].ID, ""); err == nil {
		t.Fatal("followers-only article was still publicly readable")
	}
	remoteNote, err := actions.noteOf(ctx, uri)
	if err != nil || remoteNote == nil || remoteNote.Visibility != "followers" {
		t.Fatalf("followers-only article's note visibility = %+v, error = %v", remoteNote, err)
	}
	if answer, err := change("Update", old.Add(30*time.Minute), []any{activitypub.PublicCollection}); err != nil {
		t.Fatalf("public update after privacy change: %s: %v", answer, err)
	}
	if _, err := blogs.FindVisibleByID(ctx, posts[0].ID, ""); err != nil {
		t.Fatalf("public article did not return: %v", err)
	}
	remoteNote, err = actions.noteOf(ctx, uri)
	if err != nil || remoteNote == nil || remoteNote.Visibility != "public" {
		t.Fatalf("public article's note visibility = %+v, error = %v", remoteNote, err)
	}
	attacker := &activitypub.RemoteAccount{ID: alice.ID, Host: "remote.example", URI: "https://remote.example/users/attacker"}
	deletion := activitypub.IObject{"id": "https://remote.example/activities/delete", "type": "Delete",
		"actor": attacker.URI, "object": map[string]any{"id": uri, "type": "Tombstone", "formerType": "Article"}}
	if _, err := inbox.PerformActivity(ctx, attacker, deletion, resolver); err != nil {
		t.Fatal(err)
	}
	if _, err := blogs.FindVisibleByID(ctx, posts[0].ID, ""); err != nil {
		t.Fatalf("another account removed the article: %v", err)
	}
	deletion["actor"] = actor.URI
	if _, err := inbox.PerformActivity(ctx, actor, deletion, resolver); err != nil {
		t.Fatal(err)
	}
	if _, err := blogs.FindVisibleByID(ctx, posts[0].ID, ""); err == nil {
		t.Fatal("deleted article was still publicly readable")
	}
	if answer, err := change("Create", old.Add(10*time.Minute), []any{activitypub.PublicCollection}); err != nil {
		t.Fatalf("replayed create after deletion: %s: %v", answer, err)
	}
	if replayed, err := actions.noteOf(ctx, uri); err != nil || replayed != nil {
		t.Fatalf("deleted article was recreated as a note: %+v, error = %v", replayed, err)
	}
}
