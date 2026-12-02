//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federatedinstance

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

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

// TestTheInstancesOfAPageArePackedTogether checks that a page of remote
// instances is packed in a bounded number of queries.
//
// The page read the settings of the instance for every row on its own.
func TestTheInstancesOfAPageArePackedTogether(t *testing.T) {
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

	const count = 15
	now := time.Now()
	instances := make([]*Instance, 0, count)
	for i := 0; i < count; i++ {
		instances = append(instances, &Instance{
			ID:               fmt.Sprintf("host%02d", i),
			FirstRetrievedAt: now,
			Host:             fmt.Sprintf("host%02d.example", i),
		})
	}

	queries := sqlc.New(pool)
	service := NewService(pool, queries)

	tracer.reset()
	for _, instance := range instances {
		if _, err := service.Pack(ctx, instance, true); err != nil {
			t.Fatalf("pack the instance: %v", err)
		}
	}
	_, perInstance := tracer.snapshot()
	t.Logf("instances: the per-instance path sent %d queries for %d instances", perInstance, count)

	tracer.reset()
	start := time.Now()
	out, err := service.PackMany(ctx, instances, true)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("pack the instances: %v", err)
	}
	calls, total := tracer.snapshot()
	t.Logf("instances: %d instances, %d queries, %s", len(out), total, elapsed)
	t.Logf("instances queries: %s", formatCalls(calls))

	if len(out) != count {
		t.Fatalf("the page holds %d instances, want %d", len(out), count)
	}

	if total > 3 {
		t.Fatalf("the packing of %d instances sent %d queries, want a bounded number", count, total)
	}
}
