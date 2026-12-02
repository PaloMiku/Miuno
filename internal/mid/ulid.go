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

// crockfordDigits is Crockford's base32 alphabet, the encoding used by ULID.
const crockfordDigits = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// ULIDLength is the length of a ULID.
const ULIDLength = 26

// ULIDRe matches a well formed ULID.
var ULIDRe = regexp.MustCompile(`^[0123456789ABCDEFGHJKMNPQRSTVWXYZ]{26}$`)

// ULID mints a ULID for the given creation time.
//
// The first ten characters hold the creation time in milliseconds since the
// Unix epoch and the remaining sixteen hold randomness, exactly as the
// upstream `ulid` package lays them out.
func (g *Generator) ULID(t time.Time) string {
	ms := t.UnixMilli()
	if ms < 0 {
		ms = 0
	}
	var timePart [10]byte
	for i := 9; i >= 0; i-- {
		timePart[i] = crockfordDigits[ms%32]
		ms /= 32
	}
	return string(timePart[:]) + randomFromAlphabet(crockfordDigits, 16)
}

// ULID mints a ULID using the default generator.
func ULID(t time.Time) string { return Default.ULID(t) }

// ParseULID returns the creation time encoded in a ULID.
func ParseULID(id string) (time.Time, error) {
	if len(id) < 10 {
		return time.Time{}, errors.New("mid: ULID is too short")
	}
	var ms int64
	for i := 0; i < 10; i++ {
		d := indexCrockford(id[i])
		if d < 0 {
			return time.Time{}, errInvalidCrockford
		}
		ms = ms*32 + int64(d)
	}
	return timeFromMillis(ms), nil
}

// ParseULIDFull returns the creation time and the random suffix of a ULID.
func ParseULIDFull(id string) (int64, *big.Int, error) {
	if len(id) < ULIDLength {
		return 0, nil, errors.New("mid: ULID is too short")
	}
	t, err := ParseULID(id)
	if err != nil {
		return 0, nil, err
	}
	additional, err := ParseCrockford(id[10:ULIDLength])
	if err != nil {
		return 0, nil, err
	}
	return t.UnixMilli(), additional, nil
}

// indexCrockford returns the numeric value of a Crockford base32 digit.
func indexCrockford(c byte) int {
	switch c {
	case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return int(c - '0')
	case 'A', 'B', 'C', 'D', 'E', 'F', 'G', 'H', 'J', 'K', 'M', 'N', 'P', 'Q', 'R', 'S', 'T', 'V', 'W', 'X', 'Y', 'Z':
		return int(c-'A') + 10
	}
	return -1
}
