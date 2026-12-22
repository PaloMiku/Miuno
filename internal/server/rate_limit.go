/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/PaloMiku/miuno/internal/core/ratelimit"
)

// The fallback limits of the routes that do not declare a limit of their own.
const (
	defaultEndpointLimitMax    = 300
	defaultEndpointLimitWindow = time.Minute
	publicRouteLimitMax        = 120
	publicRouteLimitWindow     = time.Minute
	authAttemptLimitMax        = 300
	mcpRequestLimitMax         = 300
	mcpDiscoveryLimitMax       = 120
)

// rateLimitRetryAfter returns the whole number of seconds a caller has to
// wait before the window of a limit ends.
func rateLimitRetryAfter(reset time.Time) int {
	wait := time.Until(reset)
	if wait <= 0 {
		return 1
	}
	seconds := int(math.Ceil(wait.Seconds()))
	if seconds < 1 {
		return 1
	}
	return seconds
}

// setRetryAfter writes the Retry-After header of a refused request.
func setRetryAfter(w http.ResponseWriter, reset time.Time) {
	w.Header().Set("Retry-After", strconv.Itoa(rateLimitRetryAfter(reset)))
}

// checkRateLimit records a hit of a limit and answers whether it is allowed.
//
// An instance that counts in Redis also counts in the process, so that a
// Redis that cannot be reached does not turn its limits off: the rules are
// the ones of the sign in route (see logins in internal/server/endpoints).
func (s *Server) checkRateLimit(key string, window time.Duration, max int) ratelimit.Decision {
	now := time.Now()
	if s.endpointLimiter == nil {
		return ratelimit.Decision{Allowed: true, Limit: max, Remaining: max, Reset: now.Add(window)}
	}
	if s.localLimiter == nil || s.endpointLimiter.IsProcess() {
		return s.endpointLimiter.Check(key, window, max)
	}
	local := s.localLimiter.Check(key, window, max)
	shared := s.endpointLimiter.Check(key, window, max)
	if !local.Allowed {
		return local
	}
	return shared
}

// checkFailedAuth records a failed authentication attempt from the address
// of the request under the given scope and reports whether it is allowed.
//
// Only failed attempts are counted: a valid token is limited per user by the
// endpoint limits, and sharing an address behind a proxy must not cap every
// signed in caller of that address.
func (s *Server) checkFailedAuth(r *http.Request, scope string) ratelimit.Decision {
	if s.cfg == nil || !s.cfg.IPRateLimitEnabled() {
		return ratelimit.Decision{Allowed: true}
	}
	actor := ratelimit.ActorKey(s.clientAddress(r))
	return s.checkRateLimit(scope+":"+actor, time.Minute, authAttemptLimitMax)
}

// allowRouteRequest applies an address based limit to a route that is not an
// endpoint of the registry.
func (s *Server) allowRouteRequest(w http.ResponseWriter, r *http.Request, name string, max int, window time.Duration) bool {
	if s.cfg == nil || !s.cfg.IPRateLimitEnabled() {
		return true
	}
	actor := ratelimit.ActorKey(s.clientAddress(r))
	decision := s.checkRateLimit("route:"+name+":"+actor, window, max)
	if !decision.Allowed {
		setRetryAfter(w, decision.Reset)
		return false
	}
	return true
}

// writeMCPRateLimit answers a refused MCP request with a JSON-RPC error.
func writeMCPRateLimit(w http.ResponseWriter, reset time.Time) {
	setRetryAfter(w, reset)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusTooManyRequests)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"jsonrpc": "2.0",
		"id":      nil,
		"error": map[string]any{
			"code":    -32000,
			"message": "Too many requests. Try again later.",
		},
	})
}
