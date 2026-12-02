//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package chart

import (
	"context"
	_ "embed"
	"os"
	"testing"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

//go:embed testdata/sql/buffer_dbtest_test/TestTheMemoryOfTheChartsIsWrittenDownAtTheFlush-01.sql
var sqlFixturebufferdbtesttestTestTheMemoryOfTheChartsIsWrittenDownAtTheFlush01 string

//go:embed testdata/sql/buffer_dbtest_test/notes-row-count.sql
var notesRowCountSQL string

//go:embed testdata/sql/buffer_dbtest_test/user-notes-day-row-count.sql
var userNotesDayRowCountSQL string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// aCounterRows answers with the number of the rows of the hour span of the
// notes chart.
func aCounterRows(t *testing.T, ctx context.Context, pool *db.Pool, table string) int {
	t.Helper()

	var query string
	switch table {
	case "__chart__notes":
		query = notesRowCountSQL
	case "__chart_day__per_user_notes":
		query = userNotesDayRowCountSQL
	default:
		t.Fatalf("no row-count fixture for %s", table)
	}
	var got int
	if err := pool.QueryRow(ctx, query).Scan(&got); err != nil {
		t.Fatalf("count the rows of %s: %v", table, err)
	}
	return got
}

// TestTheMemoryOfTheChartsIsWrittenDownAtTheFlush checks that a change that
// the memory holds is not on the disk before the flush, and that the flush
// writes it with the amounts of the changes that waited together.
func TestTheMemoryOfTheChartsIsWrittenDownAtTheFlush(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	def := Notes

	StartBuffering(pool)
	t.Cleanup(func() {
		buffering.Store(false)
		bufferMu.Lock()
		buffered = map[bufferKey]*bufferedChart{}
		bufferMu.Unlock()
	})

	if err := NewCounter(pool, def).Commit(ctx, Commit{Amounts: map[string]int{"local.inc": 1}}, nil); err != nil {
		t.Fatalf("count a change in the memory: %v", err)
	}
	if err := NewCounter(pool, def).Commit(ctx, Commit{Amounts: map[string]int{"local.inc": 2}}, nil); err != nil {
		t.Fatalf("count another change in the memory: %v", err)
	}

	if got := aCounterRows(t, ctx, pool, "__chart__notes"); got != 0 {
		t.Fatalf("the changes are on the disk before the flush (%d rows)", got)
	}

	flushAll(ctx)

	if got := aCounterRows(t, ctx, pool, "__chart__notes"); got != 1 {
		t.Fatalf("the flush wrote %d rows, want the one row of the hour", got)
	}

	var inc int
	if err := pool.QueryRow(ctx, sqlFixturebufferdbtesttestTestTheMemoryOfTheChartsIsWrittenDownAtTheFlush01).Scan(&inc); err != nil {
		t.Fatalf("read the counter: %v", err)
	}
	if inc != 3 {
		t.Fatalf("the counter holds %d, want the 3 of the changes that waited together", inc)
	}
}

// TestTheMemoryHoldsTheChartsOfTheGroupsApart checks that the changes of the
// grouped chart of the notes of an account land in the row of the group.
func TestTheMemoryHoldsTheChartsOfTheGroupsApart(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	def := PerUserNotes

	StartBuffering(pool)
	t.Cleanup(func() {
		buffering.Store(false)
		bufferMu.Lock()
		buffered = map[bufferKey]*bufferedChart{}
		bufferMu.Unlock()
	})

	alice := "user-alice"
	bob := "user-bob"
	if err := NewCounter(pool, def).Commit(ctx, Commit{Amounts: map[string]int{"total": 1}}, &alice); err != nil {
		t.Fatalf("count the change of alice: %v", err)
	}
	if err := NewCounter(pool, def).Commit(ctx, Commit{Amounts: map[string]int{"total": 1}}, &bob); err != nil {
		t.Fatalf("count the change of bob: %v", err)
	}

	flushAll(ctx)

	if got := aCounterRows(t, ctx, pool, "__chart_day__per_user_notes"); got != 2 {
		t.Fatalf("the flush wrote %d day rows, want one for each account", got)
	}
}
