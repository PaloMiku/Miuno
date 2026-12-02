//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package studio_test

import (
	_ "embed"
	"errors"
	"strings"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/deleteaccount"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	dbsettings "github.com/PaloMiku/miuno/internal/dbtest/settings"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

//go:embed testdata/sql/organization.sql
var organizationFixtures string

func organizationFixture(t *testing.T, name string) string {
	t.Helper()
	const marker = "\n-- fixture: "
	_, tail, ok := strings.Cut(organizationFixtures, marker+name+"\n")
	if !ok {
		t.Fatalf("unknown organization fixture %q", name)
	}
	statement, _, _ := strings.Cut(tail, marker)
	return statement
}

func TestStudioOrganizationConstraints(t *testing.T) {
	pool := seedStudioOrganization(t)
	for _, tc := range []struct {
		name, query, state, constraint string
	}{
		{"volume cannot claim another author", "volume-cannot-claim-another-author", "23503", "studio_collection_project_owner_fkey"},
		{"entry must use the volume project", "entry-must-use-the-volume-project", "23503", "studio_collection_entry_collection_fkey"},
		{"entry must use the volume author", "entry-must-use-the-volume-author", "23503", "studio_collection_entry_collection_fkey"},
		{"chapter must have the same author", "chapter-must-have-the-same-author", "23503", "studio_collection_entry_content_owner_fkey"},
		{"chapter must exist", "chapter-must-exist", "23503", "studio_collection_entry_content_owner_fkey"},
		{"chapter cannot be attached twice in another volume", "chapter-cannot-be-attached-twice-in-another-volume", "23505", "studio_collection_entry_pkey"},
		{"chapter positions are unique within a volume", "chapter-positions-are-unique-within-a-volume", "23505", "studio_collection_entry_position_key"},
		{"volume positions are unique within a project", "volume-positions-are-unique-within-a-project", "23505", "studio_collection_position_key"},
		{"nonempty volume cannot be deleted", "nonempty-volume-cannot-be-deleted", "23503", "studio_collection_entry_collection_fkey"},
		{"project kind", "project-kind", "23514", "studio_project_kind_check"},
		{"project status", "project-status", "23514", "studio_project_status_check"},
		{"serial state", "serial-state", "23514", "studio_project_serial_state_check"},
		{"organization version", "organization-version", "23514", "studio_project_organization_version_check"},
		{"public index version", "public-index-version", "23514", "studio_project_public_index_version_check"},
		{"volume kind", "volume-kind", "23514", "studio_collection_kind_check"},
		{"volume position", "volume-position", "23514", "studio_collection_position_check"},
		{"chapter position", "chapter-position", "23514", "studio_collection_entry_position_check"},
		{"organization request key", "organization-request-key", "23505", "studio_organization_request_pkey"},
		{"organization request id", "organization-request-id", "23514", "studio_organization_request_request_id_check"},
		{"organization request digest length", "organization-request-digest-length", "23514", "studio_organization_request_request_hash_check"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := pool.Exec(t.Context(), organizationFixture(t, tc.query))
			requireOrganizationConstraint(t, err, tc.state, tc.constraint)
		})
	}
}

func TestStudioOrganizationDeferredOrdering(t *testing.T) {
	pool := seedStudioOrganization(t)
	ctx := t.Context()
	for _, tc := range []struct {
		name, constraint, first, swap, read, firstID string
	}{
		{
			"volume", "studio_collection_position_key",
			"volume-conflict",
			"volume-swap",
			"first-volume",
			"volume-b",
		},
		{
			"chapter", "studio_collection_entry_position_key",
			"chapter-conflict",
			"chapter-swap",
			"first-chapter",
			"chapter-b",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			requireStudioError(t, err, nil)
			t.Cleanup(func() { _ = tx.Rollback(ctx) })
			_, err = tx.Exec(ctx, organizationFixture(t, "defer-ordering"))
			requireStudioError(t, err, nil)
			_, err = tx.Exec(ctx, organizationFixture(t, tc.first))
			requireStudioError(t, err, nil)
			requireOrganizationConstraint(t, tx.Commit(ctx), "23505", tc.constraint)

			err = db.Transaction(ctx, pool, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, organizationFixture(t, "defer-ordering")); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, organizationFixture(t, tc.first)); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, organizationFixture(t, tc.swap))
				return err
			})
			requireStudioError(t, err, nil)
			var first string
			requireStudioError(t, pool.QueryRow(ctx, organizationFixture(t, tc.read)).Scan(&first), nil)
			if first != tc.firstID {
				t.Fatalf("first %s = %q, want %q", tc.name, first, tc.firstID)
			}
		})
	}
}

func TestStudioOrganizationDeleteLifecycle(t *testing.T) {
	pool := seedStudioOrganization(t)
	ctx := t.Context()
	var contents, entries int
	deleted, err := pool.Exec(ctx, organizationFixture(t, "delete-empty-volume"))
	requireStudioError(t, err, nil)
	if deleted.RowsAffected() != 1 {
		t.Fatal("empty volume did not delete")
	}
	_, err = pool.Exec(ctx, organizationFixture(t, "delete-content"))
	requireStudioError(t, err, nil)
	requireStudioError(t, pool.QueryRow(ctx, organizationFixture(t, "after-delete-content")).Scan(&contents, &entries), nil)
	if contents != 0 || entries != 1 {
		t.Fatalf("after deleting a chapter: content=%d, volume entries=%d, want 0, 1", contents, entries)
	}

	dbsettings.DriveStorage(t, ctx, pool, t.TempDir())
	cfg := &config.Config{}
	accounts := deleteaccount.NewService(pool, sqlc.New(pool), cfg)
	target := &sqlc.User{ID: "author", Username: "author"}
	requireStudioError(t, accounts.Delete(ctx, target, nil), nil)
	requireStudioError(t, accounts.Purge(ctx, target), nil)

	var owned, survivor int
	requireStudioError(t, pool.QueryRow(ctx, organizationFixture(t, "after-account-purge")).Scan(&owned, &survivor), nil)
	if owned != 0 || survivor != 1 {
		t.Fatalf("after account purge: owned=%d, other author's independent document=%d, want 0, 1", owned, survivor)
	}
}

func seedStudioOrganization(t *testing.T) *db.Pool {
	t.Helper()
	pool := dbtest.Pool(t)
	ctx := t.Context()
	seedStudioUser(t, ctx, pool, "author", nil)
	seedStudioUser(t, ctx, pool, "other", nil)
	requireStudioError(t, db.Transaction(ctx, pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, organizationFixture(t, "seed"))
		return err
	}), nil)
	return pool
}

func requireOrganizationConstraint(t *testing.T, err error, state, name string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != state || pgErr.ConstraintName != name {
		t.Fatalf("error = %v, want SQLSTATE %s from %s", err, state, name)
	}
}

func TestStudioOrganizationQueriesAreAuthorScopedAndOrdered(t *testing.T) {
	pool := seedStudioOrganization(t)
	ctx := t.Context()
	q := sqlc.New(pool)
	project, err := q.CreateProjectRow(ctx, sqlc.CreateProjectRowParams{ID: "other-project", OwnerID: "other", Title: "Other novel"})
	requireStudioError(t, err, nil)
	if project.Kind != "novel" || project.Status != "draft" || project.SerialState != "ongoing" ||
		project.OrganizationVersion != 1 || project.PublicIndexVersion != 1 {
		t.Fatalf("project defaults: %+v", project)
	}
	_, err = q.GetProjectRow(ctx, sqlc.GetProjectRowParams{ID: project.ID, OwnerID: "author"})
	requireStudioError(t, err, pgx.ErrNoRows)
	firstPage, err := q.ListProjectRows(ctx, sqlc.ListProjectRowsParams{OwnerID: "author", PageSize: 1})
	requireStudioError(t, err, nil)
	if len(firstPage) != 1 || firstPage[0].ID != "project-b" {
		t.Fatalf("first project page = %+v, want project-b", firstPage)
	}
	first := firstPage[0]
	secondPage, err := q.ListProjectRows(ctx, sqlc.ListProjectRowsParams{
		OwnerID: "author", BeforeCreatedAt: first.CreatedAt, BeforeID: &first.ID, PageSize: 2,
	})
	requireStudioError(t, err, nil)
	if len(secondPage) != 1 || secondPage[0].ID != "project-a" {
		t.Fatalf("second project page = %+v, want project-a", secondPage)
	}

	createVolume := sqlc.CreateCollectionRowParams{
		ID: "volume-other", ProjectID: project.ID, OwnerID: "author", Title: "Volume", Position: 1048576,
	}
	_, err = q.CreateCollectionRow(ctx, createVolume)
	requireStudioError(t, err, pgx.ErrNoRows)
	createVolume.OwnerID = "other"
	volume, err := q.CreateCollectionRow(ctx, createVolume)
	requireStudioError(t, err, nil)
	if volume.ProjectID != project.ID || volume.OwnerID != project.OwnerID || volume.Kind != "volume" {
		t.Fatalf("volume = %+v, want a volume of %s owned by %s", volume, project.ID, project.OwnerID)
	}
	volumes, err := q.GetCollectionRows(ctx, sqlc.GetCollectionRowsParams{
		ProjectID: "project-a", OwnerID: "author", AfterPosition: 1048576, PageSize: 2,
	})
	requireStudioError(t, err, nil)
	if len(volumes) != 1 || volumes[0].ID != "volume-b" {
		t.Fatalf("volumes after first = %+v, want volume-b", volumes)
	}

	createEntry := sqlc.CreateCollectionEntryRowParams{
		ContentID: "chapter-other", CollectionID: "volume-a", ProjectID: "project-a", OwnerID: "author", Position: 3145728,
	}
	_, err = q.CreateCollectionEntryRow(ctx, createEntry)
	requireStudioError(t, err, pgx.ErrNoRows)
	createEntry.CollectionID, createEntry.OwnerID = volume.ID, "other"
	_, err = q.CreateCollectionEntryRow(ctx, createEntry)
	requireStudioError(t, err, pgx.ErrNoRows)
	createEntry.ProjectID = project.ID
	entry, err := q.CreateCollectionEntryRow(ctx, createEntry)
	requireStudioError(t, err, nil)
	if entry.ContentID != "chapter-other" || entry.CollectionID != volume.ID || entry.ProjectID != project.ID || entry.OwnerID != "other" {
		t.Fatalf("chapter entry = %+v, want chapter-other in %s", entry, volume.ID)
	}
	fetched, err := q.GetEntryByContentID(ctx, sqlc.GetEntryByContentIDParams{ContentID: entry.ContentID, OwnerID: "other"})
	requireStudioError(t, err, nil)
	if fetched != entry {
		t.Fatalf("chapter lookup = %+v, want %+v", fetched, entry)
	}
	_, err = q.GetEntryByContentID(ctx, sqlc.GetEntryByContentIDParams{ContentID: entry.ContentID, OwnerID: "author"})
	requireStudioError(t, err, pgx.ErrNoRows)

	listEntries := sqlc.GetCollectionEntryRowsParams{CollectionID: "volume-a", ProjectID: "project-a", OwnerID: "author", PageSize: 2}
	entries, err := q.GetCollectionEntryRows(ctx, listEntries)
	requireStudioError(t, err, nil)
	if len(entries) != 2 || entries[0].ContentID != "chapter-a" || entries[1].ContentID != "chapter-b" {
		t.Fatalf("chapter order = %+v, want chapter-a then chapter-b", entries)
	}
	_, err = pool.Exec(ctx, organizationFixture(t, "soft-delete-project"))
	requireStudioError(t, err, nil)
	entries, err = q.GetCollectionEntryRows(ctx, listEntries)
	requireStudioError(t, err, nil)
	if len(entries) != 0 {
		t.Fatalf("deleted project returned entries: %+v", entries)
	}
}
