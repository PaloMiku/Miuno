//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package studio_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/deleteaccount"
	"github.com/PaloMiku/miuno/internal/core/studio"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	dbsettings "github.com/PaloMiku/miuno/internal/dbtest/settings"
)

func TestStudioPublicationLifecycle(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	seedStudioUser(t, ctx, pool, "author", nil)
	seedStudioUser(t, ctx, pool, "other", nil)
	service := studio.NewService(pool, sqlc.New(pool))
	first := studio.Draft{Title: "First", Body: "first draft"}
	content, err := service.CreateDraft(ctx, "author", "create", first)
	requireStudioError(t, err, nil)
	if content.Version != 1 || content.DraftRevisionID == "" || content.ContentID == "" || content.ActivePublicationID != nil {
		t.Fatalf("initial workspace: %+v", content)
	}
	_, err = service.GetPublication(ctx, content.ContentID, true)
	requireStudioError(t, err, studio.ErrNotFound)
	_, err = service.GetWorkspace(ctx, "other", content.ContentID)
	requireStudioError(t, err, studio.ErrNotFound)
	_, err = service.SaveDraft(ctx, "other", content.ContentID, "intrude", 1, first)
	requireStudioError(t, err, studio.ErrNotFound)

	finalDraft := studio.Draft{Title: "Public title", Summary: "Summary", Body: "published text"}
	saved, err := service.SaveDraft(ctx, "author", content.ContentID, "save", 1, finalDraft)
	requireStudioError(t, err, nil)
	_, err = service.Publish(ctx, "author", content.ContentID, "old", 2, content.DraftRevisionID)
	requireStudioError(t, err, studio.ErrDraftChanged)
	published, err := service.Publish(ctx, "author", content.ContentID, "publish", 2, saved.DraftRevisionID)
	requireStudioError(t, err, nil)
	if published.ActivePublicationID == nil || published.Version != 3 {
		t.Fatalf("publication receipt: %+v", published)
	}
	next, err := service.SaveDraft(ctx, "author", content.ContentID, "next", 3, studio.Draft{Title: "Private edit", Body: "private edit"})
	requireStudioError(t, err, nil)
	public, err := service.GetPublication(ctx, content.ContentID, true)
	requireStudioError(t, err, nil)
	if public.Body != "published text" || public.Title != "Public title" || public.PublicationID != *published.ActivePublicationID {
		t.Fatalf("public snapshot changed with draft: %+v", public)
	}
	workspace, err := service.GetWorkspace(ctx, "author", content.ContentID)
	requireStudioError(t, err, nil)
	if workspace.Body != "private edit" || workspace.Version != 4 || workspace.DraftRevisionID != next.DraftRevisionID {
		t.Fatalf("wrong working draft: %+v", workspace)
	}

	withdrawn, err := service.Withdraw(ctx, "author", content.ContentID, "withdraw", 4)
	requireStudioError(t, err, nil)
	if withdrawn.ActivePublicationID != nil || withdrawn.Version != 5 {
		t.Fatalf("withdraw receipt: %+v", withdrawn)
	}
	_, err = service.GetPublication(ctx, content.ContentID, true)
	requireStudioError(t, err, studio.ErrNotFound)
	_, err = service.GetPublication(ctx, *published.ActivePublicationID, true)
	requireStudioError(t, err, studio.ErrNotFound)

	reopenedPool, err := db.Connect(ctx, db.Options{DSN: dbtest.URL(t), MaxConns: 2})
	requireStudioError(t, err, nil)
	defer reopenedPool.Close()
	restarted := studio.NewService(reopenedPool, sqlc.New(reopenedPool))
	republished, err := restarted.Publish(ctx, "author", content.ContentID, "republish", 5, next.DraftRevisionID)
	requireStudioError(t, err, nil)
	if republished.Version != 6 || republished.ActivePublicationID == nil || *republished.ActivePublicationID == *published.ActivePublicationID {
		t.Fatalf("republication reused its old identity: %+v", republished)
	}
	replay, err := restarted.Publish(ctx, "author", content.ContentID, "publish", 2, saved.DraftRevisionID)
	requireStudioError(t, err, nil)
	if replay.Version != 3 || replay.ActivePublicationID == nil || *replay.ActivePublicationID != *published.ActivePublicationID {
		t.Fatalf("lost publication response changed: %+v", replay)
	}
	public, err = restarted.GetPublication(ctx, content.ContentID, true)
	requireStudioError(t, err, nil)
	if public.Body != "private edit" {
		t.Fatalf("public body after republishing = %q", public.Body)
	}
	var publications int
	requireStudioError(t, pool.QueryRow(ctx, "SELECT count(*) FROM studio_publication").Scan(&publications), nil)
	if publications != 2 {
		t.Fatalf("publication count = %d, want 2", publications)
	}
	for _, query := range []string{"SELECT count(*) FROM note", "SELECT count(*) FROM blog_federation_event", "SELECT count(*) FROM note_federation_event"} {
		var events int
		requireStudioError(t, pool.QueryRow(ctx, query).Scan(&events), nil)
		if events != 0 {
			t.Fatalf("Studio produced a social or federation side effect: %s = %d", query, events)
		}
	}
}

func TestStudioWriteConcurrencyAndAtomicity(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	seedStudioUser(t, ctx, pool, "author", nil)
	seedStudioUser(t, ctx, pool, "other", nil)
	service := studio.NewService(pool, sqlc.New(pool))
	input := studio.Draft{Body: "draft"}
	var receipts [2]studio.WriteResult
	var errs [2]error
	raceStudio(func(i int) {
		receipts[i], errs[i] = service.CreateDraft(ctx, "author", "same-key", input)
	})
	for _, err := range errs {
		requireStudioError(t, err, nil)
	}
	content := receipts[0]
	if content.ContentID != receipts[1].ContentID || content.DraftRevisionID != receipts[1].DraftRevisionID {
		t.Fatal("replayed create returned a different workspace")
	}
	_, err := service.CreateDraft(ctx, "author", "same-key", studio.Draft{Body: "different"})
	requireStudioError(t, err, studio.ErrRequestConflict)
	other, err := service.CreateDraft(ctx, "other", "same-key", input)
	requireStudioError(t, err, nil)
	if other.ContentID == content.ContentID {
		t.Fatal("idempotency replay crossed authors")
	}

	keys := []string{"window-a", "window-b"}
	raceStudio(func(i int) {
		receipts[i], errs[i] = service.SaveDraft(ctx, "author", content.ContentID, keys[i], 1, studio.Draft{Body: keys[i]})
	})
	firstWon := errs[0] == nil && errors.Is(errs[1], studio.ErrVersionConflict)
	secondWon := errs[1] == nil && errors.Is(errs[0], studio.ErrVersionConflict)
	if !firstWon && !secondWon {
		t.Fatalf("concurrent saves = %v, want one success and one version conflict", errs)
	}
	var revisionCount int
	requireStudioError(t, pool.QueryRow(ctx, "SELECT count(*) FROM studio_revision WHERE content_id = $1", content.ContentID).Scan(&revisionCount), nil)
	if revisionCount != 2 {
		t.Fatalf("revisions after racing save = %d, want 2", revisionCount)
	}

	// Fail receipt completion after the revision and pointer have been written.
	_, err = pool.Exec(ctx, "ALTER TABLE studio_write_request ADD CONSTRAINT test_abort CHECK (request_id <> 'abort' OR result IS NULL)")
	requireStudioError(t, err, nil)
	t.Cleanup(func() {
		_, err := pool.Exec(ctx, "ALTER TABLE studio_write_request DROP CONSTRAINT IF EXISTS test_abort")
		requireStudioError(t, err, nil)
	})
	_, err = service.SaveDraft(ctx, "author", content.ContentID, "abort", 2, studio.Draft{Body: "uncommitted"})
	if err == nil {
		t.Fatal("expected injected write failure")
	}
	workspace, err := service.GetWorkspace(ctx, "author", content.ContentID)
	requireStudioError(t, err, nil)
	var claims int
	requireStudioError(t, pool.QueryRow(ctx, "SELECT count(*) FROM studio_write_request WHERE request_id = 'abort'").Scan(&claims), nil)
	requireStudioError(t, pool.QueryRow(ctx, "SELECT count(*) FROM studio_revision WHERE content_id = $1", content.ContentID).Scan(&revisionCount), nil)
	if workspace.Version != 2 || workspace.Body == "uncommitted" || claims != 0 || revisionCount != 2 {
		t.Fatalf("failed operation left state: workspace=%+v claims=%d revisions=%d", workspace, claims, revisionCount)
	}
	_, err = pool.Exec(ctx, "ALTER TABLE studio_write_request DROP CONSTRAINT test_abort")
	requireStudioError(t, err, nil)

	// A sequence survives rollback, so only the first attempt gets SQLSTATE 40001.
	_, err = pool.Exec(ctx, `
		CREATE SEQUENCE studio_test_attempt;
		CREATE FUNCTION studio_test_retry() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF nextval('studio_test_attempt') = 1 THEN
				RAISE EXCEPTION 'injected serialization failure' USING ERRCODE = '40001';
			END IF;
			RETURN NEW;
		END; $$;
		CREATE TRIGGER studio_test_retry BEFORE UPDATE ON studio_write_request
		FOR EACH ROW WHEN (NEW.request_id = 'abort') EXECUTE FUNCTION studio_test_retry();
	`)
	requireStudioError(t, err, nil)
	t.Cleanup(func() {
		_, err := pool.Exec(ctx, `DROP TRIGGER studio_test_retry ON studio_write_request;
			DROP FUNCTION studio_test_retry(); DROP SEQUENCE studio_test_attempt;`)
		requireStudioError(t, err, nil)
	})
	saved, err := service.SaveDraft(ctx, "author", content.ContentID, "abort", 2, input)
	requireStudioError(t, err, nil)
	requireStudioError(t, pool.QueryRow(ctx, "SELECT count(*) FROM studio_revision WHERE content_id = $1", content.ContentID).Scan(&revisionCount), nil)
	if saved.Version != 3 || revisionCount != 3 {
		t.Fatalf("transaction retry produced duplicate state: version=%d revisions=%d", saved.Version, revisionCount)
	}
}

func raceStudio(fn func(index int)) {
	start := make(chan struct{})
	var group sync.WaitGroup
	for i := range 2 {
		group.Go(func() {
			<-start
			fn(i)
		})
	}
	close(start)
	group.Wait()
}

func TestStudioAccountLifecycle(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	seedStudioUser(t, ctx, pool, "author", nil)
	remoteHost := "social.example"
	seedStudioUser(t, ctx, pool, "remote", &remoteHost)
	q := sqlc.New(pool)
	service := studio.NewService(pool, q)
	draft := studio.Draft{Title: "Account draft", Body: "draft text"}
	_, err := service.CreateDraft(ctx, "remote", "remote", draft)
	requireStudioError(t, err, studio.ErrIneligibleAuthor)
	_, err = service.CreateDraft(ctx, "author", "oversize", studio.Draft{Body: strings.Repeat("界", 22_000)})
	requireStudioError(t, err, studio.ErrInvalidInput)
	row, err := service.CreateDraft(ctx, "author", "create", draft)
	requireStudioError(t, err, nil)
	_, err = service.Publish(ctx, "author", row.ContentID, "publish", 1, row.DraftRevisionID)
	requireStudioError(t, err, nil)

	_, err = pool.Exec(ctx, `UPDATE "user" SET "isSuspended" = TRUE WHERE id = 'author'`)
	requireStudioError(t, err, nil)
	_, err = service.GetPublication(ctx, row.ContentID, false)
	requireStudioError(t, err, studio.ErrNotFound)
	_, err = service.Publish(ctx, "author", row.ContentID, "publish", 1, row.DraftRevisionID)
	requireStudioError(t, err, studio.ErrIneligibleAuthor)
	_, err = pool.Exec(ctx, `UPDATE "user" SET "isSuspended" = FALSE WHERE id = 'author'`)
	requireStudioError(t, err, nil)

	dbsettings.DriveStorage(t, ctx, pool, t.TempDir())
	cfg := &config.Config{}
	accounts := deleteaccount.NewService(pool, q, cfg)
	target := &sqlc.User{ID: "author", Username: "author"}
	requireStudioError(t, accounts.Delete(ctx, target, nil), nil)
	_, err = service.GetPublication(ctx, row.ContentID, true)
	requireStudioError(t, err, studio.ErrNotFound)
	_, err = service.GetWorkspace(ctx, "author", row.ContentID)
	requireStudioError(t, err, studio.ErrNotFound)
	requireStudioError(t, accounts.Purge(ctx, target), nil)
	var remaining int
	requireStudioError(t, pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM studio_content) + (SELECT count(*) FROM studio_revision)
		     + (SELECT count(*) FROM studio_document) + (SELECT count(*) FROM studio_publication)
		     + (SELECT count(*) FROM studio_write_request)`).Scan(&remaining), nil)
	if remaining != 0 {
		t.Fatalf("account purge left %d Studio rows", remaining)
	}
}

func requireStudioError(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("error = %v, want %v", got, want)
	}
}
