/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package mid implements the Misskey ID (MID) formats.
//
// Misskey assigns a different ID format per entity family so that IDs remain
// sortable by creation time and can be told apart by shape alone:
//
//	AID   10 chars  [0-9a-z]{10}    notes, users and most relations
//	AIDX  16 chars  [0-9a-z]{16}    node scoped IDs (time + node id + counter)
//	MEID  24 chars  [0-9a-f]{24}    12 hex time + 12 hex random
//	MEIDG 24 chars  g[0-9a-f]{23}   'g' prefixed MEID variant
//	OBJID 24 chars  [0-9a-f]{24}    MongoDB object-id compatible
//	ULID  26 chars  Crockford base32
//
// Every generator takes the creation timestamp explicitly so that callers can
// backdate an entity. The output is byte compatible with the TypeScript
// implementation in packages/backend/src/misc/id of the upstream project, so
// IDs minted by either implementation are interchangeable.
package mid

import (
	"crypto/rand"
	"math/big"
	"strings"
	"sync"
	"time"
)

const (
	// base36Digits is the alphabet used by the AID and AIDX formats.
	base36Digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	// hexDigits is the alphabet used by the MEID, MEIDG and OBJID formats.
	hexDigits = "0123456789abcdef"
)

// Generator mints Misskey IDs.
//
// It is safe for concurrent use.
type Generator struct {
	mu          sync.Mutex
	aidCounter  uint16
	aidxNode    string
	aidxCounter uint64
}

// NewGenerator returns a Generator seeded with random entropy.
//
// The upstream implementation seeds its AID counter from two random bytes when
// the module is loaded, so IDs minted by two processes never share a noise
// sequence.
func NewGenerator() *Generator {
	var seed [2]byte
	if _, err := rand.Read(seed[:]); err != nil {
		panic("mid: unable to read random bytes: " + err.Error())
	}
	return &Generator{
		aidCounter: uint16(seed[0]) | uint16(seed[1])<<8,
		aidxNode:   randomFromAlphabet(base36Digits, 4),
	}
}

// Default is the process wide generator.
var Default = NewGenerator()

// randomFromAlphabet returns a string of n characters drawn uniformly from
// alphabet. Characters are rejected and redrawn when they would introduce a
// modulo bias, matching the nanoid behaviour upstream relies on.
func randomFromAlphabet(alphabet string, n int) string {
	var sb strings.Builder
	sb.Grow(n)
	max := big.NewInt(int64(len(alphabet)))
	for i := 0; i < n; i++ {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic("mid: unable to read random bytes: " + err.Error())
		}
		sb.WriteByte(alphabet[v.Int64()])
	}
	return sb.String()
}

// encodeBase36Padded renders v in lowercase base36 padded on the left with '0'
// up to width characters. It never truncates, mirroring
// String.prototype.padStart.
func encodeBase36Padded(v uint64, width int) string {
	s := encodeBase36Full(v)
	return padLeft(s, width, '0')
}

// encodeBase36 renders v in lowercase base36 padded on the left with '0' up
// to width characters. Values that need more than width characters are
// truncated from the left, mirroring the padStart(...).slice(-n) idiom used
// upstream.
func encodeBase36(v uint64, width int) string {
	s := encodeBase36Full(v)
	if len(s) >= width {
		return s[len(s)-width:]
	}
	return padLeft(s, width, '0')
}

// encodeHexPadded renders v in lowercase hex padded on the left with '0' up to
// width characters. It never truncates.
func encodeHexPadded(v uint64, width int) string {
	if v == 0 {
		return strings.Repeat("0", width)
	}
	var buf [16]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = hexDigits[v%16]
		v /= 16
	}
	return padLeft(string(buf[i:]), width, '0')
}

// padLeft pads s on the left with pad up to width characters. Unlike
// encodeBase36 it never truncates, matching String.prototype.padStart.
func padLeft(s string, width int, pad byte) string {
	if len(s) >= width {
		return s
	}
	return strings.Repeat(string(pad), width-len(s)) + s
}

// ParseBase36 parses s as a base36 number.
func ParseBase36(s string) (uint64, error) {
	if s == "" {
		return 0, errInvalidBase36
	}
	var v uint64
	for i := 0; i < len(s); i++ {
		d := strings.IndexByte(base36Digits, s[i])
		if d < 0 {
			return 0, errInvalidBase36
		}
		// Guard against overflow of the 64 bit accumulator.
		if v > (^uint64(0)-uint64(d))/36 {
			return 0, errInvalidBase36
		}
		v = v*36 + uint64(d)
	}
	return v, nil
}

// ParseBase36Big parses s as a base36 number of arbitrary width. It is used
// for the noise suffix of AID and AIDX identifiers.
func ParseBase36Big(s string) (*big.Int, error) {
	v := new(big.Int)
	base := big.NewInt(36)
	for i := 0; i < len(s); i++ {
		d := strings.IndexByte(base36Digits, s[i])
		if d < 0 {
			return nil, errInvalidBase36
		}
		v.Mul(v, base)
		v.Add(v, big.NewInt(int64(d)))
	}
	return v, nil
}

// ParseHexBig parses s as a hexadecimal number of arbitrary width. It is used
// for the random suffix of the MEID family and for OBJID.
func ParseHexBig(s string) (*big.Int, error) {
	v := new(big.Int)
	base := big.NewInt(16)
	for i := 0; i < len(s); i++ {
		d := strings.IndexByte(hexDigits, s[i])
		if d < 0 {
			return nil, errInvalidHex
		}
		v.Mul(v, base)
		v.Add(v, big.NewInt(int64(d)))
	}
	return v, nil
}

// ParseCrockford parses s as a Crockford base32 number of arbitrary width.
func ParseCrockford(s string) (*big.Int, error) {
	v := new(big.Int)
	base := big.NewInt(32)
	for i := 0; i < len(s); i++ {
		d := strings.IndexByte(crockfordDigits, s[i])
		if d < 0 {
			return nil, errInvalidCrockford
		}
		v.Mul(v, base)
		v.Add(v, big.NewInt(int64(d)))
	}
	return v, nil
}

// timeFromMillis converts unix milliseconds into a time.Time.
func timeFromMillis(ms int64) time.Time {
	return time.UnixMilli(ms).UTC()
}
