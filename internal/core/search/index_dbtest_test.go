//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package search

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

//go:embed sql/drop-index-test.sql
var dropIndexTestSQL string

func TestInspectMissingIndex(t *testing.T) {
	status, err := Inspect(context.Background(), dbtest.Pool(t))
	if err != nil {
		t.Fatal(err)
	}
	if status.Ready() || status.Index {
		t.Fatalf("fresh database unexpectedly has a search index: %+v", status)
	}
}

func TestMakeIndexReportsMissingExtension(t *testing.T) {
	if os.Getenv("MIUNO_TEST_NO_PGROONGA") == "" {
		t.Skip("MIUNO_TEST_NO_PGROONGA is not set")
	}
	ctx := context.Background()
	pool := dbtest.Pool(t)
	if err := MakeIndex(ctx, pool); err == nil {
		t.Fatal("index creation succeeded without the extension")
	}
	status, err := Inspect(ctx, pool)
	if err != nil || status.Ready() {
		t.Fatalf("search index status after failure = %+v, %v", status, err)
	}
}

func TestMakeIndexWithConcurrentWrites(t *testing.T) {
	if os.Getenv("MIUNO_TEST_PGROONGA") == "" {
		t.Skip("MIUNO_TEST_PGROONGA is not set")
	}
	ctx := context.Background()
	pool := dbtest.Pool(t)
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, dropIndexTestSQL); err != nil {
			t.Errorf("remove search index: %v", err)
		}
	})
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"user"}, []string{"id", "username", "usernameLower"},
		pgx.CopyFromRows([][]any{{"author", "author", "author"}})); err != nil {
		t.Fatal(err)
	}
	notes := make([][]any, 5000)
	for i := range notes {
		notes[i] = []any{fmt.Sprintf("seed%d", i), "author", "public", "searchable note"}
	}
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"note"}, []string{"id", "userId", "visibility", "text"}, pgx.CopyFromRows(notes)); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	written := make(chan error, 1)
	go func() {
		close(started)
		_, err := pool.CopyFrom(ctx, pgx.Identifier{"note"}, []string{"id", "userId", "visibility", "text"},
			pgx.CopyFromRows([][]any{{"concurrent", "author", "public", "another searchable note"}}))
		written <- err
	}()
	<-started
	indexErr := MakeIndex(ctx, pool)
	writeErr := <-written
	if indexErr != nil {
		t.Fatalf("make search index: %v", indexErr)
	}
	if writeErr != nil {
		t.Fatalf("write while indexing: %v", writeErr)
	}
	if err := MakeIndex(ctx, pool); err != nil {
		t.Fatalf("repeat index creation: %v", err)
	}
	status, err := Inspect(ctx, pool)
	if err != nil || !status.Ready() {
		t.Fatalf("search index status = %+v, %v", status, err)
	}
	if _, err := sqlc.New(pool).NoteOfID(ctx, "concurrent"); err != nil {
		t.Fatalf("read concurrent note: %v", err)
	}
}
