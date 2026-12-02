/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package streaming

import (
	"fmt"
	"testing"
	"time"
)

// TestViewerCacheDropsAnEntryOfAUserThatWentAway checks that the entry of a user
// whose connections are gone leaves the cache when a new user arrives.
func TestViewerCacheDropsAnEntryOfAUserThatWentAway(t *testing.T) {
	cache := newViewerCache(time.Hour)

	old := &viewerEntry{}
	old.loaded = true
	old.readAt.Store(time.Now().Add(-2 * time.Hour).UnixNano())
	cache.mu.Lock()
	cache.entries["old"] = old
	cache.mu.Unlock()

	cache.entry("new")

	cache.mu.Lock()
	_, kept := cache.entries["old"]
	cache.mu.Unlock()
	if kept {
		t.Fatal("the entry of the user that went away was kept")
	}
}

// BenchmarkViewerCacheNewEntry measures the cost of the arrival of a new user
// while the cache holds the entries of an instance.
//
// A connection of a user that the cache does not hold yet pays this cost, and
// a cache that walks its entries on every arrival pays for every entry of the
// instance on the arrival of every connection.
func BenchmarkViewerCacheNewEntry(b *testing.B) {
	cache := newViewerCache(time.Hour)

	// The entries of the accounts of the instance are written directly, so
	// that the cost of the fill does not measure the walk of the cache.
	stale := time.Now().Add(-2 * time.Hour).UnixNano()
	cache.mu.Lock()
	for i := 0; i < 100000; i++ {
		entry := &viewerEntry{}
		entry.readAt.Store(stale)
		cache.entries[fmt.Sprintf("u%d", i)] = entry
	}
	cache.mu.Unlock()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cache.entry(fmt.Sprintf("new%d", i))
	}
}
