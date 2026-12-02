/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package urlpreview

import (
	"context"
	"sync"
	"time"
)

// The limits of the cache of the upstream backend.
const (
	// DefaultCacheTTL is the time a summary is kept.
	DefaultCacheTTL = time.Hour
	// DefaultCacheSize is the number of the summaries that are kept.
	DefaultCacheSize = 100
)

// Cache keeps the summaries of the pages of the web for a while.
//
// The upstream backend keeps them in the memory of the instance for an hour,
// and it keeps a hundred of them.
type Cache struct {
	mu      sync.Mutex
	entries map[string]cacheEntry
	ttl     time.Duration
	size    int
}

// cacheEntry is a summary of the cache and the time it was put in it.
type cacheEntry struct {
	summary *Result
	stored  time.Time
}

// NewCache returns a cache that keeps the summaries for the given time and
// that keeps the given number of them.
func NewCache(ttl time.Duration, size int) *Cache {
	if ttl <= 0 {
		ttl = DefaultCacheTTL
	}
	if size <= 0 {
		size = DefaultCacheSize
	}
	return &Cache{
		entries: map[string]cacheEntry{},
		ttl:     ttl,
		size:    size,
	}
}

// Fetch answers the summary of a page of the web.
//
// The summary is read out of the cache when the cache holds it, and it is
// read out of the page when the cache holds no summary of it.
func (c *Cache) Fetch(ctx context.Context, key string, fetch func(context.Context) (*Result, error)) (*Result, error) {
	if summary, ok := c.get(key); ok {
		return summary, nil
	}

	summary, err := fetch(ctx)
	if err != nil {
		return nil, err
	}

	c.set(key, summary)
	return summary, nil
}

// get reads a summary out of the cache.
func (c *Cache) get(key string) (*Result, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	entry, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	if time.Since(entry.stored) > c.ttl {
		delete(c.entries, key)
		return nil, false
	}
	return entry.summary, true
}

// set writes a summary into the cache.
//
// The cache holds a limited number of summaries, and it drops the oldest one
// when it is full.
func (c *Cache) set(key string, summary *Result) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.entries[key]; !ok && len(c.entries) >= c.size {
		oldest := ""
		oldestTime := time.Now()
		for name, entry := range c.entries {
			if entry.stored.Before(oldestTime) {
				oldest = name
				oldestTime = entry.stored
			}
		}
		if oldest != "" {
			delete(c.entries, oldest)
		}
	}

	c.entries[key] = cacheEntry{summary: summary, stored: time.Now()}
}
