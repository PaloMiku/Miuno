/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package mid

import (
	"errors"
	"regexp"
	"time"
)

// aidTime2000 is the unix timestamp in milliseconds of 2000-01-01T00:00:00Z.
// AID timestamps are stored relative to this instant so that the base36
// encoding stays short.
const aidTime2000 int64 = 946684800000

const (
	aidTimeLength  = 8
	aidNoiseLength = 2
)

// AIDRe matches a well formed AID.
var AIDRe = regexp.MustCompile(`^[0-9a-z]{10}$`)

var (
	errInvalidBase36 = errors.New("mid: invalid base36 string")
)

// AID mints an AID for the given creation time.
//
// The identifier is eight base36 characters holding the milliseconds elapsed
// since 2000-01-01 followed by two base36 characters of noise derived from a
// per process counter. The result is lexicographically sortable by creation
// time.
func (g *Generator) AID(t time.Time) string {
	g.mu.Lock()
	g.aidCounter++
	counter := g.aidCounter
	g.mu.Unlock()

	ms := t.UnixMilli() - aidTime2000
	if ms < 0 {
		ms = 0
	}
	return encodeBase36Padded(uint64(ms), aidTimeLength) + aidNoise(uint64(counter), aidNoiseLength)
}

// AID mints an AID using the default generator.
func AID(t time.Time) string { return Default.AID(t) }

// AIDTimePrefix returns the eight characters of an AID that hold the moment it
// was minted.
//
// The prefix is the boundary of a range of notes: an AID is sorted by the
// moment it was minted, so a note is older than a moment when its identifier
// is smaller than the prefix of that moment.
//
// It is a prefix and not an AID, because the noise of an AID says nothing
// about the moment it holds: the noise of two AIDs of the same moment differ,
// and a boundary that carries noise would cut the range at an arbitrary
// millisecond.
func AIDTimePrefix(t time.Time) string {
	ms := t.UnixMilli() - aidTime2000
	if ms < 0 {
		ms = 0
	}
	return encodeBase36Padded(uint64(ms), aidTimeLength)
}

// aidNoise renders the trailing noise digits of counter.
//
// The upstream implementation takes the last `width` base36 digits of the
// counter, zero padded on the left.
func aidNoise(counter uint64, width int) string {
	s := encodeBase36Full(counter)
	if len(s) < width {
		s = padLeft(s, width, '0')
	}
	return s[len(s)-width:]
}

// encodeBase36Full renders v in lowercase base36 without padding.
func encodeBase36Full(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [13]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = base36Digits[v%36]
		v /= 36
	}
	return string(buf[i:])
}

// ParseAID returns the creation time encoded in an AID.
func ParseAID(id string) (time.Time, error) {
	if len(id) < aidTimeLength {
		return time.Time{}, errors.New("mid: AID is too short")
	}
	v, err := ParseBase36(id[:aidTimeLength])
	if err != nil {
		return time.Time{}, err
	}
	return timeFromMillis(int64(v) + aidTime2000), nil
}

// ParseAIDX returns the creation time encoded in an AIDX.
func ParseAIDX(id string) (time.Time, error) {
	if len(id) < aidTimeLength {
		return time.Time{}, errors.New("mid: AIDX is too short")
	}
	v, err := ParseBase36(id[:aidTimeLength])
	if err != nil {
		return time.Time{}, err
	}
	return timeFromMillis(int64(v) + aidTime2000), nil
}
