/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package throttle bounds how often the same fact is written.
//
// A call of the API usually records something about itself: the moment a
// token was used, the address an account called from. The record is worth
// keeping and it is not worth a statement of its own on every call, because
// the second write of the same key within a window says nothing that the
// first one did not.
//
// A window belongs to one process. The instances of a cluster keep a window
// each, and each of them writes the fact once per window, so a fact is
// written at most once per window per instance rather than once for the
// cluster. That is the shape of the fact: the moment a token was last used
// and the address it was used from are read by the administration, and a
// moment that is a window old is the answer it needs.
package throttle

import (
	"slices"
	"sync"
	"time"
)

// Window answers whether a key may be written now, and takes it in.
//
// A Window is safe for concurrent use.
type Window struct {
	// window is how long a key is held once it was taken in.
	window time.Duration
	// max is the number of the keys the window holds at once.
	max int

	mu   sync.Mutex
	seen map[string]time.Time

	// now names the moment of the window, so that a test can hold the time
	// and let it pass.
	now func() time.Time
}

// New returns a Window of the given length that holds at most max keys.
//
// The window is the length of the pause between two writes of one key, and
// max bounds the memory of the window: the keys of a window that is full are
// dropped, which lets every one of them be written once more rather than
// growing without a limit.
func New(window time.Duration, max int) *Window {
	if max <= 0 {
		max = 1
	}
	return &Window{
		window: window,
		max:    max,
		seen:   make(map[string]time.Time, 64),
		now:    time.Now,
	}
}

// Allow reports whether the key may be written now, and takes it in.
//
// The caller writes the fact when the answer is true. A key that was taken
// in within the window is refused, so a key is written at most once per
// window. A write that the caller makes may fail after the key was taken in,
// and the fact is then not written until the window is over: the caller is
// recording something about a call that already succeeded, so a record that
// is a window late is better than a second answer to the call.
func (w *Window) Allow(key string) bool {
	now := w.now()

	w.mu.Lock()
	defer w.mu.Unlock()

	if at, ok := w.seen[key]; ok && now.Sub(at) < w.window {
		return false
	}

	if len(w.seen) >= w.max {
		w.makeRoom(now)
	}

	w.seen[key] = now
	return true
}

// Len returns the number of the keys the window holds.
func (w *Window) Len() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.seen)
}

// makeRoom takes the keys whose window is over out of the map, and, when the
// map is still full, the ones that are the closest to the end of theirs.
//
// The window is bounded on purpose: the keys are the identifiers of a token
// or a pair of an account and an address, and a process that kept all of them
// forever would grow with every caller it ever answered.
func (w *Window) makeRoom(now time.Time) {
	for key, at := range w.seen {
		if now.Sub(at) >= w.window {
			delete(w.seen, key)
		}
	}
	if len(w.seen) < w.max {
		return
	}

	// The map is still full of keys that were taken in within the window,
	// so the ones that are the oldest are dropped: they are the ones whose
	// window is the closest to its end, and dropping them costs the least.
	oldest := make([]string, 0, len(w.seen))
	for key := range w.seen {
		oldest = append(oldest, key)
	}
	slices.SortFunc(oldest, func(a, b string) int {
		return w.seen[a].Compare(w.seen[b])
	})
	for _, key := range oldest[:len(oldest)/2] {
		delete(w.seen, key)
	}
}
