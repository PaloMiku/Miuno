//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package studio_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

func TestStudioSchemaGuardsSnapshots(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	seedStudioUser(t, ctx, pool, "author", nil)
	if err := db.Transaction(ctx, pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO studio_content (id, owner_id, draft_revision_id)
				VALUES ('content-a', 'author', 'revision-a'), ('content-b', 'author', 'revision-b');
			INSERT INTO studio_revision (id, content_id, revision_no, title, summary)
				VALUES ('revision-a', 'content-a', 1, 'A', ''), ('revision-b', 'content-b', 1, 'B', '');
			INSERT INTO studio_document (revision_id, body)
				VALUES ('revision-a', 'one'), ('revision-b', 'two');
			INSERT INTO studio_publication (id, content_id, revision_id)
				VALUES ('publication-a', 'content-a', 'revision-a'), ('publication-b', 'content-b', 'revision-b');
			UPDATE studio_content SET active_publication_id = 'publication-a' WHERE id = 'content-a';
		`)
		return err
	}); err != nil {
		t.Fatalf("seed two documents with deferred pointers: %v", err)
	}
	for _, tc := range []struct{ name, query, code string }{
		{"draft pointer", "UPDATE studio_content SET draft_revision_id = 'revision-b' WHERE id = 'content-a'", "23503"},
		{"public pointer", "UPDATE studio_content SET active_publication_id = 'publication-b' WHERE id = 'content-a'", "23503"},
		{"publication revision", "INSERT INTO studio_publication (id, content_id, revision_id) VALUES ('bad', 'content-a', 'revision-b')", "23503"},
		{"revision sequence", "INSERT INTO studio_revision (id, content_id, revision_no, title, summary) VALUES ('dupe', 'content-a', 1, '', '')", "23505"},
		{"incomplete revision", "INSERT INTO studio_revision (id, content_id, revision_no, title, summary) VALUES ('incomplete', 'content-a', 2, '', '')", "23503"},
		{"revision immutable", "UPDATE studio_revision SET title = 'modified' WHERE id = 'revision-a'", "55000"},
		{"body immutable", "UPDATE studio_document SET body = 'modified' WHERE revision_id = 'revision-a'", "55000"},
		{"publication immutable", "UPDATE studio_publication SET published_at = now() WHERE id = 'publication-a'", "55000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := pool.Exec(ctx, tc.query)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != tc.code {
				t.Fatalf("error = %v, want SQLSTATE %s", err, tc.code)
			}
		})
	}
	var index string
	if err := pool.QueryRow(ctx, "SELECT indexdef FROM pg_indexes WHERE indexname = 'studio_content_owner_updated_idx'").Scan(&index); err != nil {
		t.Fatalf("owner list index: %v", err)
	}
}

func seedStudioUser(t *testing.T, ctx context.Context, pool *db.Pool, id string, host *string) {
	t.Helper()
	if _, err := pool.Exec(ctx, `INSERT INTO "user" (id, username, "usernameLower", host, "updatedAt") VALUES ($1, $1, $1, $2, now())`, id, host); err != nil {
		t.Fatal(err)
	}
}
