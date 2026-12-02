/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package throttle

import (
	"sync"
	"testing"
	"time"
)

// at returns a window whose clock is the given moment, and the function that
// lets it pass.
func at(start time.Time, length time.Duration, max int) (*Window, func(time.Duration)) {
	w := New(length, max)
	now := start
	w.now = func() time.Time { return now }
	return w, func(d time.Duration) { now = now.Add(d) }
}

func TestAKeyIsWrittenOncePerWindow(t *testing.T) {
	w, pass := at(time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC), time.Minute, 8)

	if !w.Allow("token") {
		t.Fatal("the first write of a key was refused")
	}
	if w.Allow("token") {
		t.Fatal("the second write of a key was taken in within the window")
	}

	// Another key is another fact.
	if !w.Allow("other") {
		t.Fatal("the first write of another key was refused")
	}

	pass(59 * time.Second)
	if w.Allow("token") {
		t.Fatal("a key was taken in before its window was over")
	}

	pass(time.Second)
	if !w.Allow("token") {
		t.Fatal("a key was refused after its window was over")
	}
}

func TestTheWindowDropsTheKeysThatAreOver(t *testing.T) {
	w, pass := at(time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC), time.Minute, 4)

	for _, key := range []string{"a", "b", "c", "d"} {
		if !w.Allow(key) {
			t.Fatalf("the first write of %q was refused", key)
		}
	}

	pass(2 * time.Minute)

	// The window is full of keys that are over, so the new one is kept
	// rather than dropping a key that is still fresh.
	if !w.Allow("e") {
		t.Fatal("a key was refused after the window of the others was over")
	}
	if w.Len() != 1 {
		t.Fatalf("the window holds %d keys, want 1", w.Len())
	}
}

func TestTheFullWindowDropsTheOldestKeys(t *testing.T) {
	w, pass := at(time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC), time.Minute, 4)

	// The keys are taken in one after the other, so the moments of the
	// window order them and the ones that are the closest to the end of
	// their window are the ones that were taken in the first place.
	for _, key := range []string{"a", "b", "c", "d"} {
		if !w.Allow(key) {
			t.Fatalf("the first write of %q was refused", key)
		}
		pass(time.Second)
	}

	if !w.Allow("e") {
		t.Fatal("a key was refused while the window had room after the drop")
	}
	if w.Len() != 3 {
		t.Fatalf("the window holds %d keys, want the two that were the oldest dropped", w.Len())
	}

	// The oldest keys are the ones that were dropped, so they may be
	// written again: the window forgets a key rather than refusing it
	// forever.
	if !w.Allow("a") {
		t.Fatal("the key that was the oldest was not dropped")
	}
	if w.Allow("d") {
		t.Fatal("a key that was still fresh was dropped")
	}
}

func TestAWindowIsSafeForConcurrentUse(t *testing.T) {
	w := New(time.Minute, 64)

	var group sync.WaitGroup
	for worker := range 8 {
		group.Add(1)
		go func() {
			defer group.Done()
			for key := range 200 {
				w.Allow(string(rune('a'+worker)) + string(rune('0'+key%10)))
			}
		}()
	}
	group.Wait()

	if w.Len() > 64 {
		t.Fatalf("the window holds %d keys, want at most 64", w.Len())
	}
}
