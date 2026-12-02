//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package blog_test

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/blog"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

//go:embed testdata/sql/federation_events_dbtest_test/events.sql
var blogFederationEventsSQL string

func TestPublicationChangesKeepFederationEvents(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := blog.NewService(pool, sqlcQueries(pool), true)
	author := anAccount(t, ctx, pool, "writer")
	post := aDraft(t, ctx, service, author, "Original")
	post, err := service.Publish(ctx, author, post.ID)
	if err != nil {
		t.Fatal(err)
	}
	firstPublication := *post.PublishedAt
	if _, err = service.Publish(ctx, author, post.ID); err != nil {
		t.Fatal(err)
	}
	post, err = service.Update(ctx, author, post.ID, blog.UpdateOptions{
		Title: "Edited", Content: "<p>edited</p>", Visibility: blog.VisibilityUnlisted, Version: post.ContentVersion,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.Update(ctx, author, post.ID, blog.UpdateOptions{
		Title: "Stale", Content: "<p>stale</p>", Visibility: blog.VisibilityPublic, Version: post.ContentVersion - 1,
	}); !errors.Is(err, blog.ErrVersionConflict) {
		t.Fatalf("stale update error = %v", err)
	}
	if _, err = service.Unpublish(ctx, author, post.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = service.Unpublish(ctx, author, post.ID); err != nil {
		t.Fatal(err)
	}
	post, err = service.Publish(ctx, author, post.ID)
	if err != nil {
		t.Fatal(err)
	}
	if post.PublishedAt == nil || !post.PublishedAt.After(firstPublication) {
		t.Fatalf("republication did not get a new publication identity: %v", post.PublishedAt)
	}
	if err = service.Delete(ctx, author, post.ID); err != nil {
		t.Fatal(err)
	}

	rows, err := pool.Query(ctx, blogFederationEventsSQL)
	if err != nil {
		t.Fatalf("read durable federation events: %v", err)
	}
	defer rows.Close()
	var kinds, titles []string
	for rows.Next() {
		var kind string
		var payload []byte
		if err := rows.Scan(&kind, &payload); err != nil {
			t.Fatal(err)
		}
		var saved blog.Post
		if err := json.Unmarshal(payload, &saved); err != nil {
			t.Fatal(err)
		}
		kinds = append(kinds, kind)
		titles = append(titles, saved.Title)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if got, want := stringsOf(kinds), "Create,Update,Delete,Create,Delete"; got != want {
		t.Fatalf("event kinds = %q, want %q", got, want)
	}
	if got, want := stringsOf(titles), "Original,Edited,Edited,Edited,Edited"; got != want {
		t.Fatalf("event snapshots = %q, want %q", got, want)
	}
}

func stringsOf(values []string) string {
	return strings.Join(values, ",")
}
