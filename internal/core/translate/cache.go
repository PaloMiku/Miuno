/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package translate

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"
)

// The size and the life of the cache of the answers.
//
// The cache is the guard of the paid services: a note that is read by many
// people is translated once, whatever the number of the readers. It is kept in
// the process, so the answers of an instance of more than one are not shared
// between them, which costs an ask per instance and no correctness.
//
// The life is bounded rather than endless, because a translation is a value
// that a service may change: a model is replaced, a glossary is added, and an
// answer that is a year old is not the answer of today.
const (
	cacheEntries = 1024
	cacheTTL     = 6 * time.Hour
)

// answers holds the answers of the translators of the process.
var answers = newCache(cacheEntries, cacheTTL)

// cache keeps the answers of the translators.
//
// It is safe for concurrent use.
type cache struct {
	mu      sync.Mutex
	entries map[string]entry
	limit   int
	ttl     time.Duration
	now     func() time.Time
}

// entry is one answer of the cache.
type entry struct {
	result Result
	expire time.Time
}

// newCache returns an empty cache.
func newCache(limit int, ttl time.Duration) *cache {
	return &cache{
		entries: map[string]entry{},
		limit:   limit,
		ttl:     ttl,
		now:     time.Now,
	}
}

// Get returns the answer of a key.
func (c *cache) Get(key string) (Result, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	found, ok := c.entries[key]
	if !ok {
		return Result{}, false
	}
	if !c.now().Before(found.expire) {
		delete(c.entries, key)
		return Result{}, false
	}
	return found.result, true
}

// Put keeps the answer of a key.
//
// A cache that is full drops the answers that expired, and then an arbitrary
// answer: the answers are equal in value, and the one that is dropped is asked
// again by the reader who wanted it.
func (c *cache) Put(key string, result Result) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.entries) >= c.limit {
		c.dropExpired()
	}
	if len(c.entries) >= c.limit {
		for k := range c.entries {
			delete(c.entries, k)
			break
		}
	}

	c.entries[key] = entry{result: result, expire: c.now().Add(c.ttl)}
}

// dropExpired removes the answers that expired.
func (c *cache) dropExpired() {
	now := c.now()
	for key, found := range c.entries {
		if !now.Before(found.expire) {
			delete(c.entries, key)
		}
	}
}

// cacheKey renders the key of an answer.
//
// The text is hashed rather than kept, because a key of a long note is as long
// as the note and the cache would hold the notes of the instance twice.
func cacheKey(tag, lang, text string) string {
	sum := sha256.Sum256([]byte(tag + "\x00" + lang + "\x00" + text))
	return hex.EncodeToString(sum[:])
}
