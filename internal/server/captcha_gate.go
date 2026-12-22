/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/captcha"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/ratelimit"
)

const (
	// captchaGateCookie is the cookie that remembers that a browser passed
	// the open-screen captcha gate.
	captchaGateCookie = "miuno_captcha_gate"
	// captchaGateRequestsPerMinute bounds how often one caller may ask the
	// gate to verify an answer.
	captchaGateRequestsPerMinute = 60
)

// captchaGateFallbackKey returns the key of a process that is used to sign
// the gate cookie when the active provider keeps no secret of its own.
func captchaGateFallbackKey() []byte {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		sum := sha256.Sum256([]byte("miuno-captcha-gate:" + time.Now().String()))
		return sum[:]
	}
	return key
}

// captchaGateSettings reads the settings of the captcha of the instance.
func (s *Server) captchaGateSettings(ctx context.Context) (captcha.Settings, error) {
	pool := s.pool()
	if pool == nil {
		return captcha.Settings{}, nil
	}
	instance, err := meta.Load(ctx, pool)
	if err != nil {
		return captcha.Settings{}, err
	}
	return captcha.SettingsOf(instance), nil
}

// captchaGateKey returns the key that signs the gate cookie for the settings.
//
// The secrets of the external providers are already held by the server and
// are the same in every instance of a cluster, so they key the cookie when one
// of them is configured. The built-in Cap provider keeps no secret, and the
// random key of the process is used for it.
func (s *Server) captchaGateKey(settings captcha.Settings) []byte {
	material := strings.Join([]string{
		settings.HcaptchaSecretKey,
		settings.McaptchaSecretKey,
		settings.RecaptchaSecretKey,
		settings.TurnstileSecretKey,
		settings.CapSecretKey,
	}, "\x00")
	if strings.Trim(material, "\x00") == "" {
		return s.captchaGateFallback
	}
	return []byte(material)
}

// captchaGatePassed reports whether the request carries a valid gate cookie.
func (s *Server) captchaGatePassed(r *http.Request, settings captcha.Settings, now time.Time) bool {
	cookie, err := r.Cookie(captchaGateCookie)
	if err != nil {
		return false
	}
	parts := strings.Split(cookie.Value, ".")
	if len(parts) != 2 {
		return false
	}
	expires, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || expires <= now.Unix() {
		return false
	}
	mac := hmac.New(sha256.New, s.captchaGateKey(settings))
	mac.Write([]byte(parts[0]))
	expected := mac.Sum(nil)
	given, err := hex.DecodeString(parts[1])
	if err != nil {
		return false
	}
	return hmac.Equal(expected, given)
}

// captchaGateTTL is how long a passed gate stays valid for the settings.
//
// An instance setting overrides the configured default, and zero turns the
// gate off.
func (s *Server) captchaGateTTL(settings captcha.Settings) time.Duration {
	if settings.GateTTLSeconds != nil {
		if *settings.GateTTLSeconds <= 0 {
			return 0
		}
		return time.Duration(*settings.GateTTLSeconds) * time.Second
	}
	if s.cfg == nil {
		return 0
	}
	return s.cfg.CaptchaGateTTL()
}

// serveCaptchaGateStatus tells the client whether it has to pass the
// open-screen captcha gate before booting.
func (s *Server) serveCaptchaGateStatus(w http.ResponseWriter, r *http.Request) {
	required := false
	if s.cfg != nil {
		settings, err := s.captchaGateSettings(r.Context())
		if err != nil {
			s.logger.Warn("read the captcha settings of the gate", "error", err)
		} else if settings.Enabled() && settings.EnableGate && s.captchaGateTTL(settings) > 0 && !s.captchaGatePassed(r, settings, time.Now()) {
			required = true
		}
	}
	writeGateJSON(w, http.StatusOK, map[string]any{"required": required})
}

// serveCaptchaGateVerify checks the answer of the client and remembers the
// passed gate in a signed cookie.
func (s *Server) serveCaptchaGateVerify(w http.ResponseWriter, r *http.Request) {
	if s.cfg == nil {
		writeGateJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	settings, err := s.captchaGateSettings(r.Context())
	if err != nil {
		s.logger.Warn("read the captcha settings of the gate", "error", err)
		writeGateJSON(w, http.StatusInternalServerError, map[string]any{"ok": false})
		return
	}
	ttl := s.captchaGateTTL(settings)
	if ttl <= 0 || !settings.Enabled() || !settings.EnableGate {
		writeGateJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if s.cfg.IPRateLimitEnabled() {
		actor := ratelimit.ActorKey(s.clientAddress(r))
		if !s.endpointLimiter.Limit(actor+":captcha-gate", time.Minute, captchaGateRequestsPerMinute) {
			writeGateJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false})
			return
		}
	}
	if s.deps == nil || s.deps.Captchas == nil {
		writeGateJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeGateJSON(w, http.StatusBadRequest, map[string]any{"ok": false})
		return
	}
	answer := func(name string) *string {
		value, ok := body[name]
		if !ok {
			return nil
		}
		text, ok := value.(string)
		if !ok {
			return nil
		}
		return &text
	}

	answers := captcha.Answers{
		Hcaptcha:  answer("hcaptcha-response"),
		Recaptcha: answer("g-recaptcha-response"),
		Turnstile: answer("turnstile-response"),
		Mcaptcha:  answer("m-captcha-response"),
		Cap:       answer("cap-response"),
	}
	if err := s.deps.Captchas.Verify(r.Context(), settings, answers); err != nil {
		writeGateJSON(w, http.StatusBadRequest, map[string]any{"ok": false})
		return
	}

	now := time.Now()
	expires := now.Add(ttl)
	value := strconv.FormatInt(expires.Unix(), 10)
	mac := hmac.New(sha256.New, s.captchaGateKey(settings))
	mac.Write([]byte(value))
	cookie := &http.Cookie{
		Name:     captchaGateCookie,
		Value:    value + "." + hex.EncodeToString(mac.Sum(nil)),
		Path:     "/",
		MaxAge:   int(ttl.Seconds()),
		Expires:  expires,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
	// HTTPS instances may terminate TLS at a proxy. Only an explicitly
	// HTTP instance can issue the gate cookie over a plain connection.
	if strings.HasPrefix(strings.ToLower(s.cfg.URL), "http://") {
		cookie.Secure = r.TLS != nil
	}
	http.SetCookie(w, cookie)
	writeGateJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func writeGateJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
