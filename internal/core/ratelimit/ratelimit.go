/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package ratelimit limits how often an actor may perform an action.
//
// The upstream backend uses the `ratelimiter` npm package on top of Redis.
// That package keeps a counter per window that starts at the maximum and is
// decremented on every hit, and it answers with the number of remaining
// hits. This package reproduces the same semantics in process, which is
// enough for a single instance and keeps the storage footprint small.
//
// The count may also be kept in Redis, which is what an instance of more than
// one needs: the limit of an actor is the limit of the instance that serves
// him, and an actor that is spread over two instances gets twice the limit he
// should have when the count is in the process of each of them.
//
// Source: the plan of the hardening of the architecture, stage B5
// (../docs/plan/04-architecture-hardening.md).
package ratelimit

import (
	"math/big"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// Limiter counts the hits of an actor inside a time window.
//
// It is safe for concurrent use.
type Limiter struct {
	mu      sync.Mutex
	windows map[string]*window
	now     func() time.Time

	// backend is the count of the limiter when it is kept somewhere else than
	// in the process, and it is nil for a limiter that counts in the process.
	//
	// The two are not mixed: a limiter that counts in the process and a
	// limiter that counts in the Redis are two different limiters, and a
	// switch between them would lose the counts of the one that was left.
	backend Backend
}

// Decision is the answer of one hit of a limiter.
//
// It carries the limit of the window, the number of the hits the window has
// left, and the moment the window ends, so that a caller that answers a
// client may tell it how much of its limit stands.
type Decision struct {
	// Allowed reports whether the hit is inside the limit.
	Allowed bool
	// Limit is the number of the hits the window allows.
	Limit int
	// Remaining is the number of the hits the window has left after this one.
	Remaining int
	// Reset is the moment the window ends.
	Reset time.Time
}

// Backend is a count of the hits of the limiters that is kept somewhere else
// than in the process.
//
// The question of a backend is the question of the limiter, and the answer of
// a backend that cannot be reached is the answer that lets the hit through:
// see the note on `redisLimiter.Limit`.
type Backend interface {
	// Check records a hit of key and reports the state of the window.
	Check(key string, duration time.Duration, max int) Decision

	// Limit records a hit of key and reports whether the hit is allowed.
	Limit(key string, duration time.Duration, max int) bool

	// Reset forgets the hits of a key.
	Reset(key string)

	// Prune drops the windows that expired.
	Prune()
}

// window is the counter of one key.
type window struct {
	hits   int
	expire time.Time
}

// NewLimiter returns an empty Limiter that counts in the process.
func NewLimiter() *Limiter {
	return &Limiter{
		windows: map[string]*window{},
		now:     time.Now,
	}
}

// NewLimiterOf returns a Limiter that counts in the given backend.
//
// A nil backend gives a limiter that counts in the process, which is the
// limiter of an instance that names no Redis.
func NewLimiterOf(backend Backend) *Limiter {
	l := NewLimiter()
	l.backend = backend
	return l
}

// IsProcess reports whether the limiter counts in the process.
//
// A nil limiter is not a process limiter: a caller that asks a limiter whether
// it may be used beside the process limiter gets a false answer from a
// limiter that is not there, rather than a panic.
func (l *Limiter) IsProcess() bool {
	return l != nil && l.backend == nil
}

// Check records a hit of key and reports the state of the window.
//
// A key is allowed as long as it was hit fewer than max times inside the
// window of the given duration. The window starts with the first hit.
func (l *Limiter) Check(key string, duration time.Duration, max int) Decision {
	if max <= 0 {
		return Decision{Limit: max}
	}

	// A limiter that counts in the Redis asks the Redis, and the counter of
	// the process is not touched: the two would be two counts of the same
	// hits, and the limit of the instance would be the sum of them.
	if l.backend != nil {
		return l.backend.Check(key, duration, max)
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	w, ok := l.windows[key]
	if !ok || !now.Before(w.expire) {
		w = &window{hits: 1, expire: now.Add(duration)}
		l.windows[key] = w
		return Decision{Allowed: true, Limit: max, Remaining: max - 1, Reset: w.expire}
	}

	if w.hits >= max {
		return Decision{Allowed: false, Limit: max, Remaining: 0, Reset: w.expire}
	}
	w.hits++
	return Decision{Allowed: true, Limit: max, Remaining: max - w.hits, Reset: w.expire}
}

// Limit records a hit of key and reports whether the hit is allowed.
func (l *Limiter) Limit(key string, duration time.Duration, max int) bool {
	return l.Check(key, duration, max).Allowed
}

// Reset forgets the hits of a key.
func (l *Limiter) Reset(key string) {
	if l.backend != nil {
		l.backend.Reset(key)
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.windows, key)
}

// Prune drops the windows that expired.
func (l *Limiter) Prune() {
	if l.backend != nil {
		l.backend.Prune()
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	for key, w := range l.windows {
		if !now.Before(w.expire) {
			delete(l.windows, key)
		}
	}
}

// ActorKey renders the key of the actor behind an address.
//
// The upstream implementation hashes the address down to its /64 prefix,
// because a single person often controls a whole IPv6 subnet. The result is
// the base36 form of the prefix bits, prefixed with `ip-`.
func ActorKey(addr string) string {
	prefix := addressPrefix(addr)
	if prefix == nil {
		return "ip-0"
	}

	return "ip-" + new(big.Int).SetBytes(prefix).Text(36)
}

// addressPrefix returns the bits of the address that identify the actor.
//
// For IPv6 the first 64 bits are used, for IPv4 the whole address.
func addressPrefix(addr string) []byte {
	host := addr
	if h, _, err := net.SplitHostPort(addr); err == nil {
		host = h
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return nil
	}

	ip, err := netip.ParseAddr(host)
	if err != nil {
		return nil
	}
	if ip.Is4() {
		v4 := ip.As4()
		return v4[:]
	}

	// An IPv4 mapped IPv6 address is treated like an IPv4 address.
	if ip.Is4In6() {
		v4 := ip.As4()
		return v4[:]
	}

	b := ip.As16()
	return b[:8]
}
