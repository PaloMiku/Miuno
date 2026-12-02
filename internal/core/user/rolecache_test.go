/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"fmt"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/db"
)

// aPool returns a pool that is only the name of an entry of the cache: the
// cache keys its entries by the pool and never reads one.
func aPool() *db.Pool { return new(db.Pool) }

// holdTheClock holds the clock of the cache at the given moment, and answers
// with the function that lets it pass.
func holdTheClock(t *testing.T, start time.Time) func(time.Duration) {
	t.Helper()

	now := start
	previous := roleCacheNow
	roleCacheNow = func() time.Time { return now }

	t.Cleanup(func() {
		roleCacheNow = previous
		ForgetRoles()
	})

	return func(d time.Duration) { now = now.Add(d) }
}

func TestTheRolesOfAnAccountAreKeptForAMoment(t *testing.T) {
	ForgetRoles()
	pass := holdTheClock(t, time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC))
	pool := aPool()

	kept := cacheRoles(pool, "alice", []Role{{ID: "role"}})
	if len(kept) != 1 {
		t.Fatalf("the roles that were kept hold %d entries, want 1", len(kept))
	}

	got, ok := cachedRoles(pool, "alice")
	if !ok {
		t.Fatal("the roles of an account that was read are not in the cache")
	}
	if len(got) != 1 || got[0].ID != "role" {
		t.Fatalf("the cache answers with %v, want the role that was kept", got)
	}

	// The cache is a property of the instance and not of the process: a
	// pool of its own is another instance.
	if _, ok := cachedRoles(aPool(), "alice"); ok {
		t.Fatal("the roles of an account were read through another pool")
	}
	if _, ok := cachedRoles(pool, "bob"); ok {
		t.Fatal("the roles of an account were read for another account")
	}

	pass(roleCacheTTL - time.Second)
	if _, ok := cachedRoles(pool, "alice"); !ok {
		t.Fatal("the roles of an account were dropped before their moment")
	}

	pass(2 * time.Second)
	if _, ok := cachedRoles(pool, "alice"); ok {
		t.Fatal("the roles of an account were kept after their moment")
	}
}

func TestForgetRolesTakesEveryAccountOut(t *testing.T) {
	ForgetRoles()
	holdTheClock(t, time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC))
	pool := aPool()

	cacheRoles(pool, "alice", []Role{{ID: "role"}})
	cacheRoles(pool, "bob", []Role{{ID: "role"}})

	// A role that changed reaches every account that holds it and every
	// account whose condition it meets, so the whole cache goes.
	ForgetRoles()

	if _, ok := cachedRoles(pool, "alice"); ok {
		t.Fatal("the roles of an account were kept after the cache was forgotten")
	}
	if _, ok := cachedRoles(pool, "bob"); ok {
		t.Fatal("the roles of an account were kept after the cache was forgotten")
	}
}

func TestTheRolesOfTheCacheAreNotWrittenThrough(t *testing.T) {
	ForgetRoles()
	holdTheClock(t, time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC))
	pool := aPool()

	// A slice with room beyond its length is what a read builds, and a
	// caller that appends to the roles it was answered must not write into
	// the slice that the cache holds.
	roles := make([]Role, 1, 4)
	roles[0] = Role{ID: "role"}

	kept := cacheRoles(pool, "alice", roles)
	kept = append(kept, Role{ID: "other"})
	if len(kept) != 2 {
		t.Fatalf("the append of a caller wrote %d roles, want 2", len(kept))
	}

	got, ok := cachedRoles(pool, "alice")
	if !ok {
		t.Fatal("the roles of an account are not in the cache")
	}
	if len(got) != 1 {
		t.Fatalf("the cache holds %d roles, want the one that was kept", len(got))
	}
}

func TestTheCacheDropsTheOldestRolesWhenItIsFull(t *testing.T) {
	ForgetRoles()
	pass := holdTheClock(t, time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC))
	pool := aPool()

	for i := range roleCacheMaxEntries {
		cacheRoles(pool, fmt.Sprintf("user%d", i), nil)
		pass(time.Millisecond)
	}
	if len(roleCache) != roleCacheMaxEntries {
		t.Fatalf("the cache holds %d entries, want %d", len(roleCache), roleCacheMaxEntries)
	}

	cacheRoles(pool, "one-more", nil)

	if len(roleCache) >= roleCacheMaxEntries {
		t.Fatalf("the cache holds %d entries, want fewer than its size", len(roleCache))
	}
	if _, ok := cachedRoles(pool, "user0"); ok {
		t.Fatal("the entry that was the oldest was kept")
	}
	if _, ok := cachedRoles(pool, "one-more"); !ok {
		t.Fatal("the entry that was made was not kept")
	}
}
