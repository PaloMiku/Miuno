//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package studio_test

import (
	"testing"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/studio"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

func TestStudioOrganizationPublicationGate(t *testing.T) {
	ctx := t.Context()
	meta.Forget()
	t.Cleanup(meta.Forget)
	pool := dbtest.Pool(t)
	seedStudioUser(t, ctx, pool, "author", nil)
	q := sqlc.New(pool)
	service := studio.NewService(pool, q)
	doc, err := service.CreateDraft(ctx, "author", "draft", studio.Draft{Title: "Public chapter", Body: "snapshot"})
	requireStudioError(t, err, nil)
	doc, err = service.Publish(ctx, "author", doc.ContentID, "publish", doc.Version, doc.DraftRevisionID)
	requireStudioError(t, err, nil)
	_, err = service.GetPublication(ctx, doc.ContentID, true)
	requireStudioError(t, err, nil)
	_, err = q.CreateProjectRow(ctx, sqlc.CreateProjectRowParams{ID: "gate-project", OwnerID: "author", Title: "Private project title"})
	requireStudioError(t, err, nil)
	_, err = q.CreateCollectionRow(ctx, sqlc.CreateCollectionRowParams{ID: "gate-volume", ProjectID: "gate-project", OwnerID: "author", Position: 1048576})
	requireStudioError(t, err, nil)
	_, err = q.CreateCollectionEntryRow(ctx, sqlc.CreateCollectionEntryRowParams{
		ContentID: doc.ContentID, CollectionID: "gate-volume", ProjectID: "gate-project", OwnerID: "author", Position: 1048576,
	})
	requireStudioError(t, err, nil)

	for _, tc := range []struct {
		status string
		want   error
	}{
		{"draft", studio.ErrNotFound}, {"public", nil}, {"withdrawn", studio.ErrNotFound}, {"deleted", studio.ErrNotFound},
	} {
		t.Run(tc.status, func(t *testing.T) {
			_, err := pool.Exec(ctx, organizationFixture(t, "gate-project-state"), tc.status)
			requireStudioError(t, err, nil)
			for _, visitor := range []bool{true, false} {
				publication, err := service.GetPublication(ctx, doc.ContentID, visitor)
				requireStudioError(t, err, tc.want)
				if tc.want == nil && publication.PublicationID != *doc.ActivePublicationID {
					t.Fatalf("publication = %+v, want %s", publication, *doc.ActivePublicationID)
				}
			}
			if tc.status == "public" {
				for _, flags := range []struct{ suspended, deleted bool }{{true, false}, {false, true}, {false, false}} {
					_, err := pool.Exec(ctx, organizationFixture(t, "gate-author-state"), flags.suspended, flags.deleted)
					requireStudioError(t, err, nil)
					if flags.suspended || flags.deleted {
						_, err = service.GetPublication(ctx, doc.ContentID, true)
						requireStudioError(t, err, studio.ErrNotFound)
					}
				}
				_, err := pool.Exec(ctx, organizationFixture(t, "gate-guest-policy"), "none")
				requireStudioError(t, err, nil)
				meta.Forget()
				_, err = service.GetPublication(ctx, doc.ContentID, true)
				requireStudioError(t, err, studio.ErrNotFound)
				_, err = service.GetPublication(ctx, doc.ContentID, false)
				requireStudioError(t, err, nil)
				_, err = pool.Exec(ctx, organizationFixture(t, "gate-guest-policy"), "local")
				requireStudioError(t, err, nil)
				meta.Forget()
				_, err = service.GetPublication(ctx, doc.ContentID, true)
				requireStudioError(t, err, nil)
			}
		})
	}
	_, err = pool.Exec(ctx, organizationFixture(t, "gate-project-state"), "public")
	requireStudioError(t, err, nil)
	_, err = service.Withdraw(ctx, "author", doc.ContentID, "withdraw", doc.Version)
	requireStudioError(t, err, nil)
	_, err = service.GetPublication(ctx, doc.ContentID, true)
	requireStudioError(t, err, studio.ErrNotFound)
}
