//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package blog_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/blog"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

func TestBlogTimelinePublicationLifecycle(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	q := sqlcQueries(pool)
	notes := note.NewService(pool, q, &config.Config{})
	service := blog.NewService(pool, q).SharePublications(notes, "https://miuno.example")
	userID := anAccount(t, ctx, pool, "timeline-author")
	draft := aDraft(t, ctx, service, userID, "An article")

	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if _, err := service.Publish(ctx, userID, draft.ID); err != nil {
				t.Errorf("publish the article: %v", err)
			}
		})
	}
	wg.Wait()
	assertNotes := func(count int) (id, text string) {
		t.Helper()
		rows, err := q.NoteUserNotes(ctx, sqlc.NoteUserNotesParams{UserID: userID, Limit: 10})
		if err != nil || len(rows) != count {
			t.Fatalf("expected %d timeline notes, got %d: %v", count, len(rows), err)
		}
		if count == 0 {
			return "", ""
		}
		got := rows[0]
		if !got.LocalOnly || got.Visibility != sqlc.NoteVisibilityEnumPublic || got.Text == nil {
			t.Fatalf("expected a public local-only note, got %+v", got)
		}
		return got.ID, *got.Text
	}
	first, text := assertNotes(1)
	if !strings.Contains(text, "An article") || !strings.Contains(text, "https://miuno.example/labs/blog/post/"+draft.Slug) {
		t.Fatalf("the timeline note has text %q", text)
	}
	if user, err := q.UserOfID(ctx, userID); err != nil || user.NotesCount != 1 {
		t.Fatalf("the count must reflect one publication, got %d: %v", user.NotesCount, err)
	}

	update := blog.UpdateOptions{Title: "Renamed article", Content: "<p>a body</p>", Visibility: blog.VisibilityPublic}
	if _, err := service.Update(ctx, userID, draft.ID, update); err != nil {
		t.Fatal(err)
	}
	if id, text := assertNotes(1); id != first || !strings.Contains(text, update.Title) {
		t.Fatalf("editing must update the same note, got %q with text %q", id, text)
	}
	update.Visibility = blog.VisibilityUnlisted
	if _, err := service.Update(ctx, userID, draft.ID, update); err != nil {
		t.Fatal(err)
	}
	assertNotes(0)
	if _, err := service.FindVisibleBySlug(ctx, draft.Slug, ""); err != nil {
		t.Fatalf("unlisted article must still be readable by URL: %v", err)
	}

	update.Visibility = blog.VisibilityPublic
	if _, err := service.Update(ctx, userID, draft.ID, update); err != nil {
		t.Fatal(err)
	}
	second, _ := assertNotes(1)
	if second == first {
		t.Fatal("republication must have a new timeline identity")
	}
	if _, err := service.Archive(ctx, userID, draft.ID); err != nil {
		t.Fatal(err)
	}
	assertNotes(0)
	if _, err := service.Publish(ctx, userID, draft.ID); err != nil {
		t.Fatal(err)
	}
	third, _ := assertNotes(1)
	if third == second {
		t.Fatal("publishing after archiving must have a new timeline identity")
	}
	announcement, err := q.NoteOfID(ctx, third)
	if err != nil {
		t.Fatal(err)
	}
	if err := notes.Delete(ctx, &announcement, false); err != nil {
		t.Fatal(err)
	}
	update.Title = "Edited after deleting the note"
	if _, err := service.Update(ctx, userID, draft.ID, update); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Publish(ctx, userID, draft.ID); err != nil {
		t.Fatal(err)
	}
	assertNotes(0)
	if _, err := service.FindVisibleBySlug(ctx, draft.Slug, ""); err != nil {
		t.Fatalf("deleting the timeline note must leave the article public: %v", err)
	}
	if _, err := service.Unpublish(ctx, userID, draft.ID); err != nil {
		t.Fatal(err)
	}
	update.Visibility = blog.VisibilityUnlisted
	if _, err := service.Update(ctx, userID, draft.ID, update); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Publish(ctx, userID, draft.ID); err != nil {
		t.Fatal(err)
	}
	assertNotes(0)
}

func TestProhibitedTitleRollsBackBlogPublication(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	q := sqlcQueries(pool)
	if _, err := q.MetaCreate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := q.MetaAdminUpdate(ctx, sqlc.MetaAdminUpdateParams{
		GivenProhibitedwords: true,
		Prohibitedwords:      []string{"blocked terms"},
	}); err != nil {
		t.Fatal(err)
	}
	notes := note.NewService(pool, q, &config.Config{})
	service := blog.NewService(pool, q, true).SharePublications(notes, "https://miuno.example")
	userID := anAccount(t, ctx, pool, "moderated-author")
	draft := aDraft(t, ctx, service, userID, "An article with blocked terms")
	if _, err := service.Publish(ctx, userID, draft.ID); !errors.Is(err, note.ErrContainsProhibitedWords) {
		t.Fatalf("publication must honor note moderation: %v", err)
	}
	post, err := service.FindByID(ctx, draft.ID)
	if err != nil || post.State != blog.StateDraft || post.PublishedAt != nil || post.OutboxID != nil {
		t.Fatalf("a rejected publication must leave the draft intact: %+v, %v", post, err)
	}
	rows, err := q.NoteUserNotes(ctx, sqlc.NoteUserNotesParams{UserID: userID, Limit: 10})
	if err != nil || len(rows) != 0 {
		t.Fatalf("a rejected publication must not generate a note: %v, %v", rows, err)
	}
}
