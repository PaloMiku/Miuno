/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"crypto/hmac"
	"crypto/rand"
	// The one time password of RFC 6238 is HMAC-SHA1, and the applications
	// that the accounts of the instance scan are written to that document.
	"crypto/sha1" //nolint:gosec // the algorithm of RFC 6238
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// totpDigits is the number of digits of a token.
	totpDigits = 6
	// totpPeriod is the length of a time step in seconds.
	totpPeriod = 30
	// totpWindow is the number of time steps that are accepted before and
	// after the current one.
	totpWindow = 1
	// totpModulus is the modulus of the token.
	totpModulus = 1000000
	// totpReplayTTL is the number of the seconds a token is remembered, so
	// that it cannot be used twice.
	//
	// The rules are the ones of the upstream implementation: the mark holds
	// for the length of the step and for the window around it.
	totpReplayTTL = time.Duration(totpPeriod*(totpWindow*2+1)) * time.Second
)

// base32Alphabet is the standard base32 alphabet of RFC 4648.
const base32Alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"

// totpSecretSize is the number of the bytes of the secret of a time based one
// time password.
//
// The rules are the ones of the `otpauth` package of the upstream backend.
const totpSecretSize = 20

// NewTOTPSecret returns a new random secret of a time based one time
// password, written in base32.
//
// The rules are the ones of the `otpauth` package of the upstream backend: the
// secret holds twenty random bytes, and they are written in base32 without
// the padding.
func NewTOTPSecret() (string, error) {
	buf := make([]byte, totpSecretSize)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("user: draw the secret of the second factor: %w", err)
	}

	return encodeBase32(buf), nil
}

// TOTPURL returns the address of the authenticator of a secret.
//
// The rules are the ones of the `otpauth` package of the upstream backend: the
// address names the kind of the password, the issuer and the label of the
// account, and holds the secret and the settings of the password.
func TOTPURL(secret, label, issuer string) string {
	return "otpauth://totp/" + encodeURIComponent(issuer) + ":" + encodeURIComponent(label) +
		"?issuer=" + encodeURIComponent(issuer) +
		"&secret=" + encodeURIComponent(secret) +
		"&algorithm=SHA1" +
		"&digits=" + strconv.Itoa(totpDigits) +
		"&period=" + strconv.Itoa(totpPeriod)
}

// TOTPCode returns the token of a secret at the given moment.
//
// The rules are the ones of the `otpauth` package of the upstream backend.
func TOTPCode(secret string, now time.Time) (string, error) {
	key, err := decodeBase32(secret)
	if err != nil {
		return "", err
	}

	return totpCode(key, uint64(now.Unix())/totpPeriod), nil
}

// encodeBase32 writes bytes in base32, without the padding.
//
// The rules are the ones of the standard base32 of RFC 4648.
func encodeBase32(data []byte) string {
	var out strings.Builder

	var buffer uint32
	var bits uint

	for _, b := range data {
		buffer = buffer<<8 | uint32(b)
		bits += 8

		for bits >= 5 {
			bits -= 5
			out.WriteByte(base32Alphabet[(buffer>>bits)&0x1f])
		}
	}

	if bits > 0 {
		out.WriteByte(base32Alphabet[(buffer<<(5-bits))&0x1f])
	}

	return out.String()
}

// encodeURIComponent escapes a text the way the function of the browser does.
//
// The rules are the ones of the `otpauth` package of the upstream backend,
// which escapes every character but the letters, the digits and the marks
// that the function of the browser leaves alone.
func encodeURIComponent(text string) string {
	const marks = "-_.!~*'()"

	var out strings.Builder

	for i := 0; i < len(text); i++ {
		c := text[i]

		switch {
		case c >= 'A' && c <= 'Z',
			c >= 'a' && c <= 'z',
			c >= '0' && c <= '9',
			strings.IndexByte(marks, c) >= 0:
			out.WriteByte(c)
		default:
			fmt.Fprintf(&out, "%%%02X", c)
		}
	}

	return out.String()
}

// VerifyTOTP reports whether the token is a valid time based one time
// password for the given base32 secret.
//
// The upstream implementation uses the `otpauth` package with six digits, a
// period of thirty seconds and a window of one step, so a token stays valid
// for a minute and a half around its step.
func VerifyTOTP(secret, token string, now time.Time) bool {
	token = strings.TrimSpace(token)
	if token == "" {
		return false
	}

	key, err := decodeBase32(secret)
	if err != nil {
		return false
	}

	counter := uint64(now.Unix()) / totpPeriod
	for delta := -totpWindow; delta <= totpWindow; delta++ {
		candidate := totpCode(key, counter+uint64(delta))
		if subtle.ConstantTimeCompare([]byte(candidate), []byte(token)) == 1 {
			return true
		}
	}
	return false
}

// usedTokens remembers the tokens of the second factors that were already
// used, so that the same token cannot be used twice.
//
// The upstream implementation keeps the tokens in Redis, so that the rule
// holds across several instances of the backend. This build keeps them in
// process, which holds as long as the instance runs.
var usedTokens = &tokenStore{items: map[string]time.Time{}}

// tokenStore holds the tokens that were already used.
type tokenStore struct {
	mu    sync.Mutex
	items map[string]time.Time
}

// use marks a token as used and reports whether it was free.
//
// The mark holds for the length of the window of the token, so that a token
// may be used again once the window of its step has passed.
func (s *tokenStore) use(key string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for k, until := range s.items {
		if !until.After(now) {
			delete(s.items, k)
		}
	}

	if until, ok := s.items[key]; ok && until.After(now) {
		return false
	}

	s.items[key] = now.Add(totpReplayTTL)

	return true
}

// VerifyTOTPOnce reports whether the token is a valid time based one time
// password for the given base32 secret, and marks it as used.
//
// The rules are the ones of the upstream implementation: the token is looked
// for in the current step and in the steps around it, and the tokens that were
// already used are remembered, so that a token cannot be used twice.
func VerifyTOTPOnce(userID, secret, token string, now time.Time) bool {
	token = strings.TrimSpace(token)
	if token == "" {
		return false
	}

	key, err := decodeBase32(secret)
	if err != nil {
		return false
	}

	counter := now.Unix() / totpPeriod

	// The upstream implementation looks at the current step first, and then at
	// the steps around it.
	for _, delta := range []int64{0, -totpWindow, totpWindow} {
		step := counter + delta
		if step < 0 {
			continue
		}

		candidate := totpCode(key, uint64(step))
		if subtle.ConstantTimeCompare([]byte(candidate), []byte(token)) != 1 {
			continue
		}

		return usedTokens.use(usedTokenKey(userID, secret, step), now)
	}

	return false
}

// usedTokenKey returns the key under which a token is remembered.
//
// The rules are the ones of the upstream implementation: the key holds the
// account, the fingerprint of the secret and the step of the token.
func usedTokenKey(userID, secret string, step int64) string {
	sum := sha256.Sum256([]byte(secret))

	return userID + ":" +
		base64.RawURLEncoding.EncodeToString(sum[:]) + ":" +
		strconv.FormatInt(step, 10)
}

// totpCode renders the token of a counter.
func totpCode(key []byte, counter uint64) string {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)

	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	value := (uint32(sum[offset])&0x7f)<<24 |
		(uint32(sum[offset+1])&0xff)<<16 |
		(uint32(sum[offset+2])&0xff)<<8 |
		uint32(sum[offset+3])&0xff

	return fmt.Sprintf("%0*d", totpDigits, value%totpModulus)
}

// decodeBase32 decodes a base32 string, ignoring the padding.
func decodeBase32(s string) ([]byte, error) {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.TrimRight(s, "=")

	out := make([]byte, 0, len(s)*5/8)
	var buffer uint32
	var bits uint

	for i := 0; i < len(s); i++ {
		idx := strings.IndexByte(base32Alphabet, s[i])
		if idx < 0 {
			return nil, fmt.Errorf("user: invalid base32 character %q", s[i])
		}
		buffer = buffer<<5 | uint32(idx)
		bits += 5
		if bits >= 8 {
			bits -= 8
			out = append(out, byte(buffer>>bits))
		}
	}

	return out, nil
}
