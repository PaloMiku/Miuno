/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package secure provides cryptographically secure random string generation.
//
// The upstream TypeScript implementation lives in
// packages/backend/src/misc/secure-rndstr.ts. It maps a random byte onto the
// alphabet with `floor(byte / 255 * len)`, which skews the distribution
// towards the first characters. This package draws uniformly instead; the
// resulting alphabet and length are identical, so tokens minted by either
// implementation remain interchangeable.
package secure

import (
	"crypto/rand"
	"errors"
	"math/big"
)

// Alphabets used by the upstream implementation.
const (
	// LowerChars is the lowercase alphanumeric alphabet.
	LowerChars = "0123456789abcdefghijklmnopqrstuvwxyz"
	// UpperChars is the mixed case alphanumeric alphabet.
	UpperChars = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
)

// ErrEmptyAlphabet is returned when an empty alphabet is supplied.
var ErrEmptyAlphabet = errors.New("secure: alphabet must not be empty")

// Rndstr returns a random string of n characters drawn uniformly from the
// given alphabet.
//
// Characters are drawn with rejection sampling so that no character is more
// likely than any other.
func Rndstr(n int, alphabet string) (string, error) {
	if alphabet == "" {
		return "", ErrEmptyAlphabet
	}
	if n <= 0 {
		return "", nil
	}

	max := big.NewInt(int64(len(alphabet)))
	out := make([]byte, n)
	for i := range out {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = alphabet[v.Int64()]
	}
	return string(out), nil
}

// Lower returns a random lowercase alphanumeric string of length n.
func Lower(n int) (string, error) { return Rndstr(n, LowerChars) }

// Upper returns a random mixed case alphanumeric string of length n.
func Upper(n int) (string, error) { return Rndstr(n, UpperChars) }
