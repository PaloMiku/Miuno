//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package following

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
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/perf_dbtest_test/anAccount-01.sql
var sqlFixtureperfdbtesttestanAccount01 string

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

// anAccount writes an account down and answers with it.
func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, name string) *sqlc.User {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestanAccount01, id, name); err != nil {
		t.Fatalf("write the account %s: %v", name, err)
	}

	account, err := sqlc.New(pool).UserOfID(ctx, id)
	if err != nil {
		t.Fatalf("read the account %s: %v", name, err)
	}
	return &account
}

// TestTheFollowingListIsPackedTogether checks that a page of follow relations
// is packed in a bounded number of queries.
//
// The page reads and packs the account of every relation, and the detailed
// form of an account holds the profile, the pins and the status of it. The
// page used to read them for every relation on its own.
func TestTheFollowingListIsPackedTogether(t *testing.T) {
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

	viewer := anAccount(t, ctx, pool, "viewer")

	const count = 20
	now := time.Now()
	relations := make([]*sqlc.Following, 0, count)
	for i := 0; i < count; i++ {
		account := anAccount(t, ctx, pool, fmt.Sprintf("account%02d", i))
		relations = append(relations, &sqlc.Following{
			ID:         mid.AID(now.Add(-time.Duration(i+1) * time.Second)),
			FollowerID: viewer.ID,
			FolloweeID: account.ID,
		})
	}

	queries := sqlc.New(pool)
	service := NewService(pool, queries, &config.Config{})

	tracer.reset()
	start := time.Now()
	packed, err := service.PackMany(ctx, relations, viewer, PackOptions{PopulateFollowee: true})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("pack the followings: %v", err)
	}
	calls, total := tracer.snapshot()
	t.Logf("followings: %d relations, %d queries, %s", len(packed), total, elapsed)
	t.Logf("following queries: %s", formatCalls(calls))

	if len(packed) != count {
		t.Fatalf("the page holds %d relations, want %d", len(packed), count)
	}

	if total > 12 {
		t.Fatalf("the packing of %d relations sent %d queries, want a bounded number", len(packed), total)
	}
}

// TestTheFollowRequestsOfAPageArePackedTogether checks that a page of follow
// requests is packed in a bounded number of queries.
//
// The page read and packed both sides of every request on their own.
func TestTheFollowRequestsOfAPageArePackedTogether(t *testing.T) {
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

	viewer := anAccount(t, ctx, pool, "viewer")

	const count = 20
	now := time.Now()
	requests := make([]*sqlc.FollowRequest, 0, count)
	for i := 0; i < count; i++ {
		account := anAccount(t, ctx, pool, fmt.Sprintf("account%02d", i))
		requests = append(requests, &sqlc.FollowRequest{
			ID:         mid.AID(now.Add(-time.Duration(i+1) * time.Second)),
			FollowerID: account.ID,
			FolloweeID: viewer.ID,
		})
	}

	queries := sqlc.New(pool)
	service := NewService(pool, queries, &config.Config{})
	accounts := user.NewService(pool, queries, &config.Config{})

	// The per-request path is what the page paid before the batch.
	tracer.reset()
	for _, request := range requests {
		for _, id := range []string{request.FollowerID, request.FolloweeID} {
			account, err := accounts.FindByID(ctx, id)
			if err != nil {
				t.Fatalf("read the account: %v", err)
			}
			if account == nil {
				t.Fatalf("the account %s is missing", id)
			}
			if _, err := accounts.Pack(ctx, account, user.PackOptions{Schema: user.SchemaLite, Me: viewer}); err != nil {
				t.Fatalf("pack the account: %v", err)
			}
		}
	}
	_, perRequest := tracer.snapshot()
	t.Logf("requests: the per-request path sent %d queries for %d requests", perRequest, count)

	tracer.reset()
	start := time.Now()
	packed, err := service.PackRequests(ctx, requests, viewer)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("pack the follow requests: %v", err)
	}
	calls, total := tracer.snapshot()
	t.Logf("requests: %d requests, %d queries, %s", len(packed), total, elapsed)
	t.Logf("request queries: %s", formatCalls(calls))

	if len(packed) != count {
		t.Fatalf("the page holds %d requests, want %d", len(packed), count)
	}
	if packed[0]["id"] != requests[0].ID {
		t.Fatalf("the page starts with %v, want %s", packed[0]["id"], requests[0].ID)
	}

	if total > 10 {
		t.Fatalf("the packing of %d requests sent %d queries, want a bounded number", len(packed), total)
	}
}
