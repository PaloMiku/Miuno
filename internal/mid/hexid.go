/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package mid

import (
	"errors"
	"math/big"
	"regexp"
	"time"
)

// MEID and OBJID share the same 24 character shape.
const (
	meidTimeLength   = 12
	meidRandomLength = 12
	meidLength       = meidTimeLength + meidRandomLength

	objIDTimeLength   = 8
	objIDRandomLength = 16
	objIDLength       = objIDTimeLength + objIDRandomLength
)

// meidEpochOffset is added to the creation time so that the hexadecimal
// encoding never produces a leading zero run that would be indistinguishable
// from the all zero id.
const meidEpochOffset int64 = 0x800000000000

// MEIDRe matches a well formed MEID.
var MEIDRe = regexp.MustCompile(`^[0-9a-f]{24}$`)

// MEIDGRe matches a well formed MEIDG.
var MEIDGRe = regexp.MustCompile(`^g[0-9a-f]{23}$`)

// ObjectIDRe matches a well formed MongoDB compatible object id.
var ObjectIDRe = regexp.MustCompile(`^[0-9a-f]{24}$`)

// MEID mints a MEID for the given creation time.
//
// A MEID is twelve hexadecimal characters of creation time followed by twelve
// hexadecimal characters of randomness.
func (g *Generator) MEID(t time.Time) string {
	ms := t.UnixMilli()
	if ms < 0 {
		ms = 0
	}
	if ms == 0 {
		return "0" + randomFromAlphabet(hexDigits, meidRandomLength)
	}
	timePart := encodeHexPadded(uint64(ms+meidEpochOffset), meidTimeLength)
	return timePart + randomFromAlphabet(hexDigits, meidRandomLength)
}

// MEID mints a MEID using the default generator.
func MEID(t time.Time) string { return Default.MEID(t) }

// ParseMEID returns the creation time encoded in a MEID.
func ParseMEID(id string) (time.Time, error) {
	if len(id) < meidTimeLength {
		return time.Time{}, errors.New("mid: MEID is too short")
	}
	v, err := ParseHexBig(id[:meidTimeLength])
	if err != nil {
		return time.Time{}, err
	}
	return timeFromMillis(v.Int64() - meidEpochOffset), nil
}

// ParseMEIDFull returns the creation time and the random suffix of a MEID.
func ParseMEIDFull(id string) (int64, *big.Int, error) {
	if len(id) < meidLength {
		return 0, nil, errors.New("mid: MEID is too short")
	}
	v, err := ParseHexBig(id[:meidTimeLength])
	if err != nil {
		return 0, nil, err
	}
	additional, err := ParseHexBig(id[meidTimeLength:meidLength])
	if err != nil {
		return 0, nil, err
	}
	return v.Int64() - meidEpochOffset, additional, nil
}

// MEIDG mints a MEIDG for the given creation time.
//
// A MEIDG is the letter 'g', eleven hexadecimal characters of creation time
// and twelve hexadecimal characters of randomness. Unlike MEID it needs no
// epoch offset because the prefix already guarantees a fixed width.
func (g *Generator) MEIDG(t time.Time) string {
	ms := t.UnixMilli()
	if ms < 0 {
		ms = 0
	}
	timePart := "0"
	if ms != 0 {
		timePart = encodeHexPadded(uint64(ms), 11)
	}
	return "g" + timePart + randomFromAlphabet(hexDigits, meidRandomLength)
}

// MEIDG mints a MEIDG using the default generator.
func MEIDG(t time.Time) string { return Default.MEIDG(t) }

// ParseMEIDG returns the creation time encoded in a MEIDG.
func ParseMEIDG(id string) (time.Time, error) {
	if len(id) < 12 {
		return time.Time{}, errors.New("mid: MEIDG is too short")
	}
	v, err := ParseHexBig(id[1:12])
	if err != nil {
		return time.Time{}, err
	}
	return timeFromMillis(v.Int64()), nil
}

// ParseMEIDGFull returns the creation time and the random suffix of a MEIDG.
func ParseMEIDGFull(id string) (int64, *big.Int, error) {
	if len(id) < meidLength {
		return 0, nil, errors.New("mid: MEIDG is too short")
	}
	v, err := ParseHexBig(id[1:12])
	if err != nil {
		return 0, nil, err
	}
	additional, err := ParseHexBig(id[12:meidLength])
	if err != nil {
		return 0, nil, err
	}
	return v.Int64(), additional, nil
}

// ObjectID mints a MongoDB compatible object id.
//
// The first eight hexadecimal characters hold the creation time truncated to
// whole seconds and the remaining sixteen hold randomness. The epoch itself
// is encoded as a single '0' so that the id keeps its 24 character shape
// relative to the upstream implementation.
func (g *Generator) ObjectID(t time.Time) string {
	ms := t.UnixMilli()
	if ms < 0 {
		ms = 0
	}
	timePart := "0"
	if ms != 0 {
		timePart = encodeHexPadded(uint64(ms/1000), objIDTimeLength)
	}
	return timePart + randomFromAlphabet(hexDigits, objIDRandomLength)
}

// ObjectID mints an object id using the default generator.
func ObjectID(t time.Time) string { return Default.ObjectID(t) }

// ParseObjectID returns the creation time encoded in an object id.
func ParseObjectID(id string) (time.Time, error) {
	if len(id) < objIDTimeLength {
		return time.Time{}, errors.New("mid: object id is too short")
	}
	v, err := ParseHexBig(id[:objIDTimeLength])
	if err != nil {
		return time.Time{}, err
	}
	return timeFromMillis(v.Int64() * 1000), nil
}

// ParseObjectIDFull returns the creation time and the random suffix of an
// object id.
func ParseObjectIDFull(id string) (int64, *big.Int, error) {
	if len(id) < objIDLength {
		return 0, nil, errors.New("mid: object id is too short")
	}
	v, err := ParseHexBig(id[:objIDTimeLength])
	if err != nil {
		return 0, nil, err
	}
	additional, err := ParseHexBig(id[objIDTimeLength:objIDLength])
	if err != nil {
		return 0, nil, err
	}
	return v.Int64() * 1000, additional, nil
}
