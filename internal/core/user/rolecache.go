/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"slices"
	"sync"
	"time"

	"github.com/PaloMiku/miuno/internal/db"
)

// The roles of an account are what every call that asks what the account may
// do is built on: the privilege of the caller, the policies of it and the
// factor of the limits of it all start from the roles. A single call reads
// them two or three times over — the gate of the endpoint asks for the
// privilege, the limit asks for the policies, and the handler may ask for
// either again — and a read is two queries, three for an account whose
// instance holds a role with a condition.
//
// The answer is a property of the account rather than of the call, so the
// process keeps it for a moment, the way it keeps the settings of the
// instance (meta.Load). A write of the roles takes the answer away in the
// process that writes (ForgetRoles), and a process that did not write sees
// the new roles within roleCacheTTL.
//
// The cache belongs to the package rather than to a Service, because a
// Service is made per call site — the note domain, the role domain and the
// composition root each make one over the same pool — and a cache that each
// of them held alone would answer nothing for the others.

// roleCacheTTL is the time the roles of an account live in the memory of the
// process.
//
// The window is how late a change of the roles may be in the cluster: the
// process that writes forgets at once, and another process that serves the
// same account keeps what it read for this long. Thirty seconds is short
// enough that a moderator who was demoted is a demoted moderator within a
// moment, and long enough that the calls a client sends at once — the page
// of a timeline is several calls — read the roles once.
const roleCacheTTL = 30 * time.Second

// roleCacheMaxEntries bounds the memory of the cache.
//
// The entry of an account is a few role rows, so the number is worth a few
// megabytes at worst. An instance that reaches it has more accounts calling
// within a window than the cache is meant to hold, and the ones that are the
// closest to the end of their window are dropped then.
const roleCacheMaxEntries = 4096

// roleCacheKey names an entry.
//
// The pool is a part of it, because a process may hold more than one: the
// tests of a package make a database per binary, and a cache keyed by the
// account alone would answer one of them with the roles of another.
type roleCacheKey struct {
	pool   *db.Pool
	userID string
}

// roleCacheEntry is the roles of an account and the moment they are read
// again.
type roleCacheEntry struct {
	roles   []Role
	expires time.Time
}

var (
	// roleCache holds the roles as the process read them.
	roleCacheMu sync.RWMutex
	roleCache   = map[roleCacheKey]roleCacheEntry{}

	// roleCacheNow names the moment for the cache of the roles, so that a
	// test can hold the time and let it pass.
	roleCacheNow = time.Now
)

// cachedRoles returns the roles of an account that the process holds.
//
// The slice is shared with the other callers of the cache, so it is returned
// with its capacity cut to its length: a caller that appends to it writes a
// slice of its own rather than through the one the cache holds. A caller
// reads the roles and never changes them.
func cachedRoles(pool *db.Pool, userID string) ([]Role, bool) {
	if pool == nil || userID == "" {
		return nil, false
	}

	key := roleCacheKey{pool: pool, userID: userID}

	roleCacheMu.RLock()
	entry, ok := roleCache[key]
	roleCacheMu.RUnlock()
	if !ok || !roleCacheNow().Before(entry.expires) {
		return nil, false
	}

	return entry.roles[:len(entry.roles):len(entry.roles)], true
}

// cacheRoles keeps the roles of an account for a moment.
//
// It answers with the slice it kept, which is the one the caller hands out:
// the caller of the roles reads them, and a slice whose capacity is cut to
// its length cannot be written through by an append of another caller.
func cacheRoles(pool *db.Pool, userID string, roles []Role) []Role {
	kept := roles[:len(roles):len(roles)]
	if pool == nil || userID == "" {
		return kept
	}

	now := roleCacheNow()
	key := roleCacheKey{pool: pool, userID: userID}

	roleCacheMu.Lock()
	defer roleCacheMu.Unlock()

	if len(roleCache) >= roleCacheMaxEntries {
		makeRoomForRoles(now)
	}
	roleCache[key] = roleCacheEntry{roles: kept, expires: now.Add(roleCacheTTL)}

	return kept
}

// ForgetRoles takes the roles of every account out of the memory of the
// process, so that the next call reads them from the tables again.
//
// A writer of the roles calls it: an assignment that was made or taken away,
// and a role that was made, changed or taken away, change the answer for
// every account that holds it and for every account whose condition it
// meets. The whole cache goes rather than the entry of one account, because
// the accounts a role reaches are not the ones it was assigned to: a
// conditional role is held by every account its condition holds for, and the
// query of the roles of an account does not say which of them it read.
func ForgetRoles() {
	roleCacheMu.Lock()
	defer roleCacheMu.Unlock()
	clear(roleCache)
}

// makeRoomForRoles takes the entries whose moment is over out of the cache,
// and, when it is still full, the ones that are the closest to the end of
// theirs.
//
// It is called with the lock of the cache held.
func makeRoomForRoles(now time.Time) {
	for key, entry := range roleCache {
		if !now.Before(entry.expires) {
			delete(roleCache, key)
		}
	}
	if len(roleCache) < roleCacheMaxEntries {
		return
	}

	oldest := make([]roleCacheKey, 0, len(roleCache))
	for key := range roleCache {
		oldest = append(oldest, key)
	}
	slices.SortFunc(oldest, func(a, b roleCacheKey) int {
		return roleCache[a].expires.Compare(roleCache[b].expires)
	})
	for _, key := range oldest[:len(oldest)/2] {
		delete(roleCache, key)
	}
}
