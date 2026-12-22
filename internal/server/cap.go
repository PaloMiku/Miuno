/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/captcha"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/ratelimit"
)

// capRequestsPerMinute bounds how often one caller may ask the built-in
// challenge service for a challenge or redeem one.
const capRequestsPerMinute = 60

// capBuiltin returns the built-in Cap challenge service, when the instance
// holds one.
func (s *Server) capBuiltin() *captcha.Builtin {
	if s.deps == nil || s.deps.Captchas == nil {
		return nil
	}
	return s.deps.Captchas.Builtin()
}

// allowCapRequest applies the rate limit of the built-in challenge routes.
func (s *Server) allowCapRequest(r *http.Request, action string) bool {
	if s.cfg == nil || !s.cfg.IPRateLimitEnabled() {
		return true
	}
	actor := ratelimit.ActorKey(s.clientAddress(r))
	return s.endpointLimiter.Limit(actor+":cap-"+action, time.Minute, capRequestsPerMinute)
}

// capRouteSettings reads the settings of the built-in Cap routes and reports
// whether the site key of the route is the one the instance configured. An
// instance that names no site key accepts any key.
func (s *Server) capRouteSettings(r *http.Request) (difficulty int, allowed bool) {
	pool := s.pool()
	if pool == nil {
		return 0, true
	}
	instance, err := meta.Load(r.Context(), pool)
	if err != nil {
		s.logger.Warn("read the captcha settings", "error", err)
		return 0, false
	}
	if instance.CapSiteKey != nil && *instance.CapSiteKey != "" &&
		*instance.CapSiteKey != r.PathValue("sitekey") {
		return 0, false
	}
	if instance.CapDifficulty != nil {
		difficulty = *instance.CapDifficulty
	}
	return difficulty, true
}

// serveCapChallenge answers the challenge endpoint of the built-in Cap
// compatible challenge service.
func (s *Server) serveCapChallenge(w http.ResponseWriter, r *http.Request) {
	difficulty, allowed := s.capRouteSettings(r)
	if !allowed {
		http.NotFound(w, r)
		return
	}
	if !s.allowCapRequest(r, "challenge") {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}

	builtin := s.capBuiltin()
	if builtin == nil {
		http.Error(w, "captcha service is unavailable", http.StatusServiceUnavailable)
		return
	}

	challenge, err := builtin.CreateChallenge(difficulty)
	if err != nil {
		if errors.Is(err, captcha.ErrTooManyChallenges) {
			http.Error(w, "challenge service is busy", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, "failed to create challenge", http.StatusInternalServerError)
		return
	}

	writeCapJSON(w, http.StatusOK, challenge)
}

// serveCapRedeem answers the redeem endpoint of the built-in Cap compatible
// challenge service.
func (s *Server) serveCapRedeem(w http.ResponseWriter, r *http.Request) {
	if _, allowed := s.capRouteSettings(r); !allowed {
		http.NotFound(w, r)
		return
	}
	if !s.allowCapRequest(r, "redeem") {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}

	builtin := s.capBuiltin()
	if builtin == nil {
		http.Error(w, "captcha service is unavailable", http.StatusServiceUnavailable)
		return
	}

	var request captcha.BuiltinRedeemRequest
	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeCapJSON(w, http.StatusBadRequest, captcha.BuiltinRedeemResponse{
			Success: false,
			Error:   "Invalid body",
		})
		return
	}

	writeCapJSON(w, http.StatusOK, builtin.RedeemChallenge(request))
}

func writeCapJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
