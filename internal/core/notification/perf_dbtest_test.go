//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notification_test

import (
	"context"
	_ "embed"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/perf_dbtest_test/TestTheNotificationsOfAPageArePackedTogether-01.sql
var sqlFixtureperfdbtesttestTestTheNotificationsOfAPageArePackedTogether01 string

//go:embed testdata/sql/perf_dbtest_test/TestTheNotificationsOfAPageArePackedTogether-02.sql
var sqlFixtureperfdbtesttestTestTheNotificationsOfAPageArePackedTogether02 string

//go:embed testdata/sql/perf_dbtest_test/TestTheNotificationsOfAPageArePackedTogether-03.sql
var sqlFixtureperfdbtesttestTestTheNotificationsOfAPageArePackedTogether03 string

// queryTracer counts the queries of a pool by the name the compiler gave them.
type queryTracer struct {
	mu    sync.Mutex
	calls map[string]int
	total int
}

func (q *queryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.total++
	q.calls[queryName(data.SQL)]++
	return ctx
}

func (q *queryTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (q *queryTracer) reset() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.calls = map[string]int{}
	q.total = 0
}

func (q *queryTracer) snapshot() (map[string]int, int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make(map[string]int, len(q.calls))
	for name, count := range q.calls {
		out[name] = count
	}
	return out, q.total
}

func queryName(sql string) string {
	const marker = "-- name: "
	index := strings.Index(sql, marker)
	if index < 0 {
		return "other"
	}
	rest := sql[index+len(marker):]
	end := strings.IndexAny(rest, " \n")
	if end < 0 {
		return rest
	}
	return rest[:end]
}

func formatCalls(calls map[string]int) string {
	names := make([]string, 0, len(calls))
	for name := range calls {
		names = append(names, name)
	}
	sort.Strings(names)

	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, fmt.Sprintf("%s=%d", name, calls[name]))
	}
	return strings.Join(out, " ")
}

// TestTheNotificationsOfAPageArePackedTogether checks that the notifications of
// a page are packed in a bounded number of queries.
//
// Every notification of the page points at a note and at the account that
// caused it, and the packing used to read the note and the account of every
// notification on its own: the page sent a round of queries for every row.
func TestTheNotificationsOfAPageArePackedTogether(t *testing.T) {
	ctx := context.Background()
	dbtest.Pool(t)
	url := dbtest.URL(t)

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("read the address of the database: %v", err)
	}
	tracer := &queryTracer{calls: map[string]int{}}
	cfg.ConnConfig.Tracer = tracer
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open the traced pool: %v", err)
	}
	defer pool.Close()

	now := time.Now()
	viewerID := mid.AID(now)
	if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestTheNotificationsOfAPageArePackedTogether01, viewerID); err != nil {
		t.Fatalf("write the viewer: %v", err)
	}

	const count = 10
	rows := make([]*sqlc.Notification, 0, count)
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("author%02d", i)
		authorID := mid.AID(now.Add(-time.Duration(i+1) * time.Minute))
		if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestTheNotificationsOfAPageArePackedTogether02, authorID, name); err != nil {
			t.Fatalf("write the account %s: %v", name, err)
		}

		noteID := mid.AID(now.Add(-time.Duration(i+1) * time.Second))
		if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestTheNotificationsOfAPageArePackedTogether03, noteID, authorID, fmt.Sprintf("note %d", i)); err != nil {
			t.Fatalf("write the note of %s: %v", name, err)
		}

		rows = append(rows, &sqlc.Notification{
			ID:         mid.AID(now.Add(-time.Duration(i+1) * time.Millisecond)),
			CreatedAt:  now,
			Type:       "reaction",
			NotifierID: authorID,
			NoteID:     noteID,
			Reaction:   "👍",
		})
	}

	queries := sqlc.New(pool)
	notification.SetNotePacker(pool, note.NewService(pool, queries, &config.Config{}))
	service := notification.NewService(pool, queries, &config.Config{})

	notifications := make([]sqlc.Notification, 0, count)
	for _, n := range rows {
		notifications = append(notifications, *n)
	}

	tracer.reset()
	start := time.Now()
	packed, err := service.PackMany(ctx, notifications, &sqlc.User{ID: viewerID})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("pack the notifications: %v", err)
	}
	calls, total := tracer.snapshot()
	t.Logf("packing: %d notifications, %d queries, %s", len(packed), total, elapsed)
	t.Logf("packing queries: %s", formatCalls(calls))

	if len(packed) != count {
		t.Fatalf("the page holds %d notifications, want %d", len(packed), count)
	}

	// The notes and the accounts of the page are read for the whole page, so
	// the number of the queries may not grow with the number of the rows. The
	// page sent 94 queries before the batch was read together.
	if total > 14 {
		t.Fatalf("the packing of %d notifications sent %d queries, want a bounded number", len(packed), total)
	}
}
