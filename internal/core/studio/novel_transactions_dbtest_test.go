//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package studio_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/deleteaccount"
	"github.com/PaloMiku/miuno/internal/core/studio"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	dbsettings "github.com/PaloMiku/miuno/internal/dbtest/settings"
	"github.com/jackc/pgx/v5"
)

func TestStudioNovelCreateChapterFailureAndRetry(t *testing.T) {
	t.Run("rollback after receipt write fails", func(t *testing.T) {
		n := novel(t)
		n.exec("organization-create-rollback")
		t.Cleanup(func() { n.exec("organization-create-rollback-cleanup") })
		placement := studio.ChapterPlacement{CollectionID: n.volume.CollectionID}
		_, err := n.service.CreateChapter(t.Context(), novelAuthor, n.project.ProjectID,
			orgWrite("rollback", 2), placement, novelDraft("rolled back"))
		requireOrganizationConstraint(t, err, "23514", "test_organization_no_receipt")
		if got := n.creationCounts(); got != [5]int{} {
			t.Fatalf("failed create left content, revision, document, entry or key: %v", got)
		}
		n.assertVersions(2, 1)
		first := n.chapter("first", 2, placement)
		second := n.chapter("second", 3, placement)
		_, err = n.service.ReorderChapters(t.Context(), novelAuthor, n.project.ProjectID, placement.CollectionID,
			orgWrite("rollback", 4), []string{second.ContentID, first.ContentID})
		requireOrganizationConstraint(t, err, "23514", "test_organization_no_receipt")
		n.assertChapterOrder(placement.CollectionID, first.ContentID, second.ContentID)
		n.assertVersions(4, 1)
	})
	for _, fixture := range []string{"organization-retry-serialization", "organization-retry-deadlock"} {
		t.Run(fixture, func(t *testing.T) {
			n := novel(t)
			n.exec("organization-retry-function")
			t.Cleanup(func() { n.exec("organization-retry-cleanup") })
			n.exec(fixture)
			placement := studio.ChapterPlacement{CollectionID: n.volume.CollectionID}
			result := n.chapter("retry", 2, placement)
			var attempts int
			requireStudioError(t, n.pool.QueryRow(t.Context(), organizationFixture(t, "organization-retry-attempts")).Scan(&attempts), nil)
			if attempts != 2 {
				t.Fatalf("transaction attempts = %d, want 2", attempts)
			}
			replay, err := n.service.CreateChapter(t.Context(), novelAuthor, n.project.ProjectID,
				orgWrite("retry", 2), placement, novelDraft("retry"))
			requireStudioError(t, err, nil)
			if !reflect.DeepEqual(replay, result) || n.creationCounts() != [5]int{1, 1, 1, 1, 1} {
				t.Fatalf("retry/replay produced a second document: result=%+v replay=%+v counts=%v", result, replay, n.creationCounts())
			}
			n.assertVersions(3, 1)
		})
	}
}

func TestStudioNovelConcurrentOrdering(t *testing.T) {
	n := novel(t)
	placement := studio.ChapterPlacement{CollectionID: n.volume.CollectionID}
	a := n.chapter("chapter-a", 2, placement)
	b := n.chapter("chapter-b", 3, placement)
	c := n.chapter("chapter-c", 4, placement)
	var failures [2]error
	raceStudio(func(i int) {
		if i == 0 {
			_, failures[i] = n.service.MoveChapter(t.Context(), novelAuthor, n.project.ProjectID, a.ContentID, orgWrite("move-a", 5), placement)
		} else {
			_, failures[i] = n.service.MoveChapter(t.Context(), novelAuthor, n.project.ProjectID, c.ContentID, orgWrite("move-c", 5),
				studio.ChapterPlacement{CollectionID: placement.CollectionID, BeforeContentID: a.ContentID})
		}
	})
	switch {
	case failures[0] == nil && errors.Is(failures[1], studio.ErrOrganizationConflict):
		n.assertChapterOrder(placement.CollectionID, b.ContentID, c.ContentID, a.ContentID)
	case failures[1] == nil && errors.Is(failures[0], studio.ErrOrganizationConflict):
		n.assertChapterOrder(placement.CollectionID, c.ContentID, a.ContentID, b.ContentID)
	default:
		t.Fatalf("parallel structural edits = %v, want one success and one conflict", failures)
	}
	n.assertVersions(6, 1)
}

func TestStudioNovelConcurrentPublication(t *testing.T) {
	t.Run("publish and cross-volume move", func(t *testing.T) {
		n := novel(t)
		ctx, s, id := t.Context(), n.service, n.project.ProjectID
		target, err := s.CreateCollection(ctx, novelAuthor, id, orgWrite("destination", 2), studio.CreateVolume{OrganizationText: studio.OrganizationText{Title: "Second"}})
		requireStudioError(t, err, nil)
		v := studio.ChapterPlacement{CollectionID: n.volume.CollectionID}
		first := n.chapter("already-published", 3, v)
		_ = n.publish("first", *first.Workspace)
		second := n.chapter("moving", 4, v)
		n.setProjectStatus("public", 5, studio.ProjectPublic)
		var failures [2]error
		var moved studio.OrganizationResult
		raceStudio(func(i int) {
			if i == 0 {
				_, failures[i] = s.Publish(ctx, novelAuthor, second.ContentID, "publish-moving", 1, second.Workspace.DraftRevisionID)
			} else {
				moved, failures[i] = s.MoveChapter(ctx, novelAuthor, id, second.ContentID, orgWrite("move", 6), studio.ChapterPlacement{CollectionID: target.CollectionID})
			}
		})
		for _, err := range failures {
			requireStudioError(t, err, nil)
		}
		switch moved.PublicIndexVersion {
		case 2: // Move completed while the chapter was private.
			n.assertVersions(7, 3)
		case 4: // Publish first, then move a visible chapter.
			n.assertVersions(7, 4)
		default:
			t.Fatalf("unexpected move receipt: %+v", moved)
		}
		n.assertChapterOrder(target.CollectionID, second.ContentID)
		_, err = s.GetPublication(ctx, second.ContentID, false)
		requireStudioError(t, err, nil)
	})
	t.Run("withdraw and detach", func(t *testing.T) {
		n := novel(t)
		ctx, s, id := t.Context(), n.service, n.project.ProjectID
		c := n.chapter("chapter", 2, studio.ChapterPlacement{CollectionID: n.volume.CollectionID})
		published := n.publish("chapter", *c.Workspace)
		n.setProjectStatus("public", 3, studio.ProjectPublic)
		var failures [2]error
		raceStudio(func(i int) {
			if i == 0 {
				_, failures[i] = s.Withdraw(ctx, novelAuthor, c.ContentID, "withdraw", published.Version)
			} else {
				_, failures[i] = s.RemoveChapter(ctx, novelAuthor, id, c.ContentID, orgWrite("remove", 4), studio.ChapterRemoval{
					Mode: studio.WithdrawAndDetachChapter, ExpectedActivePublicationID: published.ActivePublicationID,
				})
			}
		})
		switch {
		case failures[0] == nil && errors.Is(failures[1], studio.ErrPublicationChanged):
			n.assertVersions(4, 3)
		case failures[1] == nil && errors.Is(failures[0], studio.ErrVersionConflict):
			n.assertVersions(5, 3)
		default:
			t.Fatalf("withdraw/remove = %v, want one removal of the active publication", failures)
		}
		_, err := s.GetPublication(ctx, c.ContentID, false)
		requireStudioError(t, err, studio.ErrNotFound)
	})
	t.Run("withdraw project and publish chapter", func(t *testing.T) {
		n := novel(t)
		ctx, s, id := t.Context(), n.service, n.project.ProjectID
		c := n.chapter("first", 2, studio.ChapterPlacement{CollectionID: n.volume.CollectionID})
		published := n.publish("first", *c.Workspace)
		n.setProjectStatus("open", 3, studio.ProjectPublic)
		var failures [2]error
		var withdrawn studio.OrganizationResult
		raceStudio(func(i int) {
			if i == 0 {
				_, failures[i] = s.Publish(ctx, novelAuthor, c.ContentID, "republish", published.Version, published.DraftRevisionID)
			} else {
				status := studio.ProjectWithdrawn
				withdrawn, failures[i] = s.UpdateProject(ctx, novelAuthor, id, orgWrite("close", 4), studio.ProjectUpdate{Status: &status})
			}
		})
		for _, err := range failures {
			requireStudioError(t, err, nil)
		}
		if withdrawn.PublicIndexVersion != 3 && withdrawn.PublicIndexVersion != 4 {
			t.Fatalf("withdraw result = %+v, want index 3 or 4", withdrawn)
		}
		n.assertVersions(5, withdrawn.PublicIndexVersion)
		_, err := s.GetPublication(ctx, c.ContentID, false)
		requireStudioError(t, err, studio.ErrNotFound)
	})
}

func TestStudioNovelPublishRechecksNewAttachment(t *testing.T) {
	n := novel(t)
	ctx, s, id := t.Context(), n.service, n.project.ProjectID
	v := studio.ChapterPlacement{CollectionID: n.volume.CollectionID}
	anchor := n.chapter("anchor", 2, v)
	_ = n.publish("anchor", *anchor.Workspace)
	n.setProjectStatus("open", 3, studio.ProjectPublic)
	independent, err := s.CreateDraft(ctx, novelAuthor, "independent", novelDraft("Independent"))
	requireStudioError(t, err, nil)

	pause := n.pauseEntryInsert()
	defer pause.Rollback(ctx)
	attached, published := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := s.AttachChapter(ctx, novelAuthor, id, independent.ContentID, orgWrite("attach", 4), v)
		attached <- err
	}()
	n.waitForLock("name: CreateCollectionEntryRow")
	go func() {
		_, err := s.Publish(ctx, novelAuthor, independent.ContentID, "publish-attaching", independent.Version, independent.DraftRevisionID)
		published <- err
	}()
	n.waitForLock("name: StudioLockContent")
	requireStudioError(t, pause.Commit(ctx), nil)
	requireStudioError(t, <-attached, nil)
	requireStudioError(t, <-published, nil)
	n.assertVersions(5, 3)
	_, err = s.GetPublication(ctx, independent.ContentID, false)
	requireStudioError(t, err, nil)
}

func TestStudioNovelAccountDeletionWaitsForWrite(t *testing.T) {
	n := novel(t)
	ctx, s, id := t.Context(), n.service, n.project.ProjectID
	pause := n.pauseEntryInsert()
	defer pause.Rollback(ctx)
	created, deleted := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := s.CreateChapter(ctx, novelAuthor, id, orgWrite("pending", 2),
			studio.ChapterPlacement{CollectionID: n.volume.CollectionID}, novelDraft("pending"))
		created <- err
	}()
	n.waitForLock("name: CreateCollectionEntryRow")
	dbsettings.DriveStorage(t, ctx, n.pool, t.TempDir())
	cfg := &config.Config{}
	accounts := deleteaccount.NewService(n.pool, n.q, cfg)
	owner := &sqlc.User{ID: novelAuthor, Username: novelAuthor}
	go func() { deleted <- accounts.Delete(ctx, owner, nil) }()
	n.waitForLock("name: UserMarkDeleted")
	requireStudioError(t, pause.Commit(ctx), nil)
	requireStudioError(t, <-created, nil)
	requireStudioError(t, <-deleted, nil)
	_, err := s.GetProject(ctx, novelAuthor, id)
	requireStudioError(t, err, studio.ErrNotFound)
	_, err = s.CreateChapter(ctx, novelAuthor, id, orgWrite("after-delete", 3),
		studio.ChapterPlacement{CollectionID: n.volume.CollectionID}, novelDraft("after"))
	requireStudioError(t, err, studio.ErrIneligibleAuthor)
	requireStudioError(t, accounts.Purge(ctx, owner), nil)
	var remaining int
	requireStudioError(t, n.pool.QueryRow(ctx, organizationFixture(t, "organization-project-count"), novelAuthor).Scan(&remaining), nil)
	if n.creationCounts() != [5]int{} || remaining != 0 {
		t.Fatalf("purge left project or chapter data: projects=%d counts=%v", remaining, n.creationCounts())
	}
}

func TestStudioNovelMaximumPositionRebalances(t *testing.T) {
	n := novel(t)
	ctx, s, id := t.Context(), n.service, n.project.ProjectID
	v := n.volume.CollectionID
	n.exec("organization-set-collection-position", v, int64(math.MaxInt64))
	nextVolume, err := s.CreateCollection(ctx, novelAuthor, id, orgWrite("at-boundary", 2), studio.CreateVolume{OrganizationText: studio.OrganizationText{Title: "Second"}})
	requireStudioError(t, err, nil)
	volumeRows, err := n.q.GetCollectionRows(ctx, sqlc.GetCollectionRowsParams{ProjectID: id, OwnerID: novelAuthor, PageSize: 4})
	requireStudioError(t, err, nil)
	if len(volumeRows) != 2 || volumeRows[0].ID != v || volumeRows[1].ID != nextVolume.CollectionID ||
		volumeRows[0].Position <= 0 || volumeRows[1].Position <= volumeRows[0].Position {
		t.Fatalf("positions after BIGINT tail collision: %+v", volumeRows)
	}
	placement := studio.ChapterPlacement{CollectionID: v}
	a := n.chapter("max-position", 3, placement)
	n.exec("organization-set-chapter-position", a.ContentID, int64(math.MaxInt64))
	b := n.chapter("new-tail", 4, placement)
	n.assertChapterOrder(v, a.ContentID, b.ContentID)
	n.assertVersions(5, 1)
}

func (n *novelFixture) exec(fixture string, args ...any) {
	n.t.Helper()
	_, err := n.pool.Exec(context.WithoutCancel(n.t.Context()), organizationFixture(n.t, fixture), args...)
	requireStudioError(n.t, err, nil)
}

func (n *novelFixture) creationCounts() [5]int {
	n.t.Helper()
	var counts [5]int
	requireStudioError(n.t, n.pool.QueryRow(n.t.Context(), organizationFixture(n.t, "organization-create-counts")).
		Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4]), nil)
	return counts
}

func (n *novelFixture) pauseEntryInsert() pgx.Tx {
	n.t.Helper()
	n.exec("organization-install-pause")
	n.t.Cleanup(func() { n.exec("organization-drop-pause") })
	ctx := n.t.Context()
	tx, err := n.pool.Begin(ctx)
	requireStudioError(n.t, err, nil)
	_, err = tx.Exec(ctx, organizationFixture(n.t, "organization-hold-pause"))
	requireStudioError(n.t, err, nil)
	return tx
}

func (n *novelFixture) waitForLock(query string) {
	n.t.Helper()
	ctx, cancel := context.WithTimeout(n.t.Context(), 5*time.Second)
	defer cancel()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		var waiting bool
		err := n.pool.QueryRow(ctx, organizationFixture(n.t, "organization-waiting-query"), query).Scan(&waiting)
		requireStudioError(n.t, err, nil)
		if waiting {
			return
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			n.t.Fatalf("query %q did not wait on a lock", query)
		}
	}
}
