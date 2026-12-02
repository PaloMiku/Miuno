/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/ratelimit"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// denyingBackend refuses every hit.
type denyingBackend struct{}

func (denyingBackend) Check(string, time.Duration, int) ratelimit.Decision {
	return ratelimit.Decision{Allowed: false}
}

func (denyingBackend) Limit(string, time.Duration, int) bool { return false }
func (denyingBackend) Reset(string)                          {}
func (denyingBackend) Prune()                                {}

// unreachableLimiter returns a limiter whose Redis refuses the connection
// quickly, so that its fail-open path is exercised without a delay.
func unreachableLimiter(t *testing.T, prefix string) *ratelimit.Limiter {
	t.Helper()

	client := redis.NewClient(&redis.Options{
		Addr: "127.0.0.1:1",
		// The dialer fails at once rather than waiting for a refused
		// connection, so that the window of the process limiter of the
		// passkey survives the failed questions of the Redis.
		Dialer: func(context.Context, string, string) (net.Conn, error) {
			return nil, errors.New("the test Redis is unreachable")
		},
		DialerRetries: 1,
		MaxRetries:    -1,
	})
	t.Cleanup(func() { _ = client.Close() })

	return ratelimit.NewRedisLimiter(client, prefix)
}

// signinRequest returns a request of an address that no other test uses.
func signinRequest(remoteAddr string, limiter *ratelimit.Limiter) *api.Request {
	return &api.Request{
		RemoteAddr: remoteAddr,
		Deps: &api.Deps{
			Config:  &config.Config{},
			Limiter: limiter,
		},
	}
}

func TestSigninRateLimitSurvivesAnUnreachableRedis(t *testing.T) {
	const address = "198.51.100.10:1234"
	actor := ratelimit.ActorKey(address)
	t.Cleanup(func() {
		signinLimiter.Reset(actor + ":signin:min")
		signinLimiter.Reset(actor + ":signin")
	})

	req := signinRequest(address, unreachableLimiter(t, "test:signin:unreachable:"))

	if err := checkSigninRateLimit(req); err != nil {
		t.Fatalf("the first sign in was refused: %v", err)
	}

	err := checkSigninRateLimit(req)
	var raw *api.RawError
	if !errors.As(err, &raw) || raw.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("the second sign in = %v, want a rate limited error", err)
	}
}

func TestSigninRateLimitStillAppliesTheSharedLimiter(t *testing.T) {
	const address = "198.51.100.11:1234"
	actor := ratelimit.ActorKey(address)
	t.Cleanup(func() {
		signinLimiter.Reset(actor + ":signin:min")
		signinLimiter.Reset(actor + ":signin")
	})

	req := signinRequest(address, ratelimit.NewLimiterOf(denyingBackend{}))

	err := checkSigninRateLimit(req)
	var raw *api.RawError
	if !errors.As(err, &raw) || raw.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("the sign in = %v, want a rate limited error", err)
	}
}

func TestPasskeyRateLimitSurvivesAnUnreachableRedis(t *testing.T) {
	const address = "198.51.100.12:1234"
	actor := ratelimit.ActorKey(address)
	t.Cleanup(func() {
		passkeyLimiter.Reset(actor + ":passkey:min")
		passkeyLimiter.Reset(actor + ":passkey")
	})

	req := signinRequest(address, unreachableLimiter(t, "test:passkey:unreachable:"))

	if err := checkPasskeyRateLimit(req); err != nil {
		t.Fatalf("the first passkey sign in was refused: %v", err)
	}

	err := checkPasskeyRateLimit(req)
	var raw *api.RawError
	if !errors.As(err, &raw) || raw.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("the second passkey sign in = %v, want a rate limited error", err)
	}
}

func TestPasskeyRateLimitStillAppliesTheSharedLimiter(t *testing.T) {
	const address = "198.51.100.13:1234"
	actor := ratelimit.ActorKey(address)
	t.Cleanup(func() {
		passkeyLimiter.Reset(actor + ":passkey:min")
		passkeyLimiter.Reset(actor + ":passkey")
	})

	req := signinRequest(address, ratelimit.NewLimiterOf(denyingBackend{}))

	err := checkPasskeyRateLimit(req)
	var raw *api.RawError
	if !errors.As(err, &raw) || raw.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("the passkey sign in = %v, want a rate limited error", err)
	}
}
