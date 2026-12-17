/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package ai

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"
)

const (
	cacheEntries = 1024
	cacheTTL     = 6 * time.Hour
)

// cache keeps the answers of the AI features of the process.
//
// It is safe for concurrent use.
type cache struct {
	mu      sync.Mutex
	entries map[string]entry
	limit   int
	ttl     time.Duration
	now     func() time.Time
}

type entry struct {
	value  any
	expire time.Time
}

func newCache(limit int, ttl time.Duration) *cache {
	return &cache{
		entries: map[string]entry{},
		limit:   limit,
		ttl:     ttl,
		now:     time.Now,
	}
}

func (c *cache) Get(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	found, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	if !c.now().Before(found.expire) {
		delete(c.entries, key)
		return nil, false
	}
	return found.value, true
}

func (c *cache) Put(key string, value any) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.now()
	if len(c.entries) >= c.limit {
		for k, e := range c.entries {
			if !now.Before(e.expire) {
				delete(c.entries, k)
			}
		}
		for k := range c.entries {
			if len(c.entries) < c.limit {
				break
			}
			delete(c.entries, k)
		}
	}
	c.entries[key] = entry{value: value, expire: now.Add(c.ttl)}
}

func cacheKey(feature, tag, scope, text string) string {
	sum := sha256.Sum256([]byte(text))
	return feature + "\x00" + tag + "\x00" + scope + "\x00" + hex.EncodeToString(sum[:])
}
