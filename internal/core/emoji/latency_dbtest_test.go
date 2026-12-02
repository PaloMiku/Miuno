//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package emoji_test

import (
	"context"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

// seedEmojis writes size emojis of each kind with one statement. The names
// are unique, so the index of local names accepts every row.
func seedEmojis(t *testing.T, ctx context.Context, size int) {
	t.Helper()

	pool := dbtest.Pool(t)
	if _, err := pool.Exec(ctx, `TRUNCATE emoji`); err != nil {
		t.Fatalf("clear the emojis: %v", err)
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO emoji (id, "updatedAt", name, host, "originalUrl", uri, type, aliases, category, "publicUrl", license, "localOnly", "isSensitive", "roleIdsThatCanBeUsedThisEmojiAsReaction")
		SELECT
			'e' || lpad(i::text, 31, '0'),
			now() - (i || ' seconds')::interval,
			'bulk-' || i,
			CASE WHEN i % 2 = 0 THEN NULL ELSE 'remote.example' END,
			'http://miuno.test/files/bulk-' || i,
			CASE WHEN i % 2 = 0 THEN NULL ELSE 'https://remote.example/files/' || i END,
			'image/png',
			ARRAY['alias-' || (i % 50)],
			'category-' || (i % 20),
			'http://miuno.test/files/bulk-' || i,
			'license-' || (i % 5),
			i % 2 = 0,
			i % 7 = 0,
			ARRAY[]::varchar[]
		FROM generate_series(1, $1) AS i
	`, size)
	if err != nil {
		t.Fatalf("seed %d emojis: %v", size, err)
	}
}

func percentile(samples []time.Duration, fraction float64) time.Duration {
	if len(samples) == 0 {
		return 0
	}
	sorted := append([]time.Duration(nil), samples...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	index := int(float64(len(sorted)-1) * fraction)
	return sorted[index]
}

// TestFetchLatency records the latency of the list queries on a synthetic
// instance. It is a measurement, not an assertion: the numbers are logged so
// that a change of the query can be compared with the numbers before it.
func TestFetchLatency(t *testing.T) {
	ctx, _, _, service, _ := newEmojiService(t)

	name := "bulk-123"
	alias := "alias-7"

	cases := []struct {
		name  string
		query *emoji.FetchQuery
		page  int
		limit int
		keys  []string
	}{
		{name: "first-page-25", limit: 25, keys: []string{"-updatedAt"}},
		{name: "first-page-100", limit: 100, keys: []string{"-updatedAt"}},
		{name: "fifth-page-25", limit: 25, page: 5, keys: []string{"-updatedAt"}},
		{name: "name-search", limit: 25, query: &emoji.FetchQuery{Name: &name}},
		{name: "alias-search", limit: 25, query: &emoji.FetchQuery{Aliases: &alias}},
		{name: "category-filter", limit: 25, query: &emoji.FetchQuery{Category: ptr("category-3")}},
		{name: "multi-sort", limit: 25, keys: []string{"+category", "-name", "+id"}},
		{name: "empty-result", limit: 25, query: &emoji.FetchQuery{Name: ptr("no-such-emoji-xyz")}},
		{name: "local-only", limit: 25, query: &emoji.FetchQuery{HostType: "local"}},
		{name: "remote-only", limit: 25, query: &emoji.FetchQuery{HostType: "remote"}},
	}

	for _, size := range []int{1000, 10000} {
		t.Run(fmt.Sprintf("%d", size), func(t *testing.T) {
			seedEmojis(t, ctx, size)

			for _, test := range cases {
				// Warm up the connection and the statement cache.
				if _, err := service.Fetch(ctx, emoji.FetchOptions{
					Query: test.query, Limit: test.limit, Page: test.page, SortKeys: test.keys,
				}); err != nil {
					t.Fatalf("%s: warm up: %v", test.name, err)
				}

				samples := make([]time.Duration, 0, 30)
				rows := 0
				for i := 0; i < 30; i++ {
					started := time.Now()
					result, err := service.Fetch(ctx, emoji.FetchOptions{
						Query: test.query, Limit: test.limit, Page: test.page, SortKeys: test.keys,
					})
					elapsed := time.Since(started)
					if err != nil {
						t.Fatalf("%s: read: %v", test.name, err)
					}
					if len(result.Emojis) > test.limit {
						t.Fatalf("%s: %d rows for the limit %d", test.name, len(result.Emojis), test.limit)
					}
					rows = len(result.Emojis)
					samples = append(samples, elapsed)
				}

				t.Logf("%s: p50=%s p95=%s rows=%d", test.name,
					percentile(samples, 0.50).Round(time.Microsecond),
					percentile(samples, 0.95).Round(time.Microsecond),
					rows)
			}
		})
	}
}
