/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package ratelimit

import (
	"testing"
	"time"
)

func TestLimiterCheck(t *testing.T) {
	now := time.Unix(1_000, 0)
	limiter := NewLimiter()
	limiter.now = func() time.Time { return now }

	first := limiter.Check("actor", time.Minute, 3)
	if !first.Allowed || first.Limit != 3 || first.Remaining != 2 {
		t.Fatalf("the first hit = %+v, want allowed with two left", first)
	}
	if !first.Reset.Equal(now.Add(time.Minute)) {
		t.Errorf("the reset of the first hit = %v, want %v", first.Reset, now.Add(time.Minute))
	}

	second := limiter.Check("actor", time.Minute, 3)
	third := limiter.Check("actor", time.Minute, 3)
	if !second.Allowed || second.Remaining != 1 {
		t.Errorf("the second hit = %+v, want allowed with one left", second)
	}
	if !third.Allowed || third.Remaining != 0 {
		t.Errorf("the third hit = %+v, want allowed with none left", third)
	}

	fourth := limiter.Check("actor", time.Minute, 3)
	if fourth.Allowed || fourth.Remaining != 0 {
		t.Errorf("the fourth hit = %+v, want refused with none left", fourth)
	}

	now = now.Add(time.Minute)
	next := limiter.Check("actor", time.Minute, 3)
	if !next.Allowed || next.Remaining != 2 {
		t.Errorf("the hit of the next window = %+v, want allowed with two left", next)
	}
}

func TestLimiterCheckOfAnotherKey(t *testing.T) {
	limiter := NewLimiter()

	if decision := limiter.Check("one", time.Minute, 1); !decision.Allowed {
		t.Fatalf("the first key was refused: %+v", decision)
	}
	if decision := limiter.Check("one", time.Minute, 1); decision.Allowed {
		t.Errorf("the second hit of the first key was allowed: %+v", decision)
	}
	if decision := limiter.Check("two", time.Minute, 1); !decision.Allowed {
		t.Errorf("the first hit of the second key was refused: %+v", decision)
	}
}

func TestLimiterCheckWithoutLimit(t *testing.T) {
	decision := NewLimiter().Check("actor", time.Minute, 0)
	if decision.Allowed {
		t.Errorf("a limit of zero allowed the hit: %+v", decision)
	}
}

// fakeBackend answers the checks with one decision.
type fakeBackend struct {
	decision Decision
	checks   int
	limits   int
}

func (f *fakeBackend) Check(string, time.Duration, int) Decision {
	f.checks++
	return f.decision
}

func (f *fakeBackend) Limit(string, time.Duration, int) bool {
	f.limits++
	return f.decision.Allowed
}

func (f *fakeBackend) Reset(string) {}

func (f *fakeBackend) Prune() {}

func TestLimiterUsesTheBackend(t *testing.T) {
	backend := &fakeBackend{decision: Decision{Allowed: true, Limit: 5, Remaining: 4}}
	limiter := NewLimiterOf(backend)

	if got := limiter.Check("actor", time.Minute, 5); got != backend.decision {
		t.Errorf("Check = %+v, want the decision of the backend %+v", got, backend.decision)
	}
	if backend.checks != 1 {
		t.Errorf("the backend was checked %d times, want 1", backend.checks)
	}

	if !limiter.Limit("actor", time.Minute, 5) {
		t.Error("Limit = false, want the answer of the backend")
	}
	if backend.checks != 2 {
		t.Errorf("Limit reached the backend %d times through Check, want 2", backend.checks)
	}
	if backend.limits != 0 {
		t.Errorf("Limit called the limit of the backend %d times, want 0", backend.limits)
	}
}

func TestLimiterIsProcess(t *testing.T) {
	if !NewLimiter().IsProcess() {
		t.Error("a limiter of the process did not report itself as one")
	}
	if NewLimiterOf(&fakeBackend{}).IsProcess() {
		t.Error("a limiter with a backend reported itself as a limiter of the process")
	}
	var missing *Limiter
	if missing.IsProcess() {
		t.Error("a nil limiter reported itself as a limiter of the process")
	}
}
