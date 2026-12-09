/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package urlpreview

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"golang.org/x/net/html"
)

// trim trims the text the way the language of the scripts trims it.
//
// The language of the scripts trims the byte order mark as well, which the
// standard library of Go does not.
func trim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		return r == '\uFEFF' || unicode.IsSpace(r)
	})
}

// clip cuts the text at the given number of units of UTF-16.
//
// The upstream library counts the units of UTF-16 and not the bytes, so a
// title of Japanese characters is cut at a third of the number of its bytes.
func clip(s string, max int) string {
	if trim(s) == "" {
		return s
	}

	s = trim(s)
	if utf16Len(s) > max {
		return substrUTF16(s, max) + "..."
	}
	return s
}

// utf16Len counts the units of UTF-16 of the text.
func utf16Len(s string) int {
	return len(utf16.Encode([]rune(s)))
}

// substrUTF16 cuts the text at the given number of units of UTF-16.
//
// A unit that is the half of a pair of units is written as the character of
// the replacement, the way the language of the scripts writes it.
func substrUTF16(s string, max int) string {
	units := utf16.Encode([]rune(s))
	if len(units) <= max {
		return s
	}
	return string(utf16.Decode(units[:max]))
}

// decode reads the entities of the text.
//
// The upstream library reads them with the library html-entities of Node, and
// the standard library of the web reads the same ones.
func decode(s string) string {
	return html.UnescapeString(s)
}

// parseInt reads the number at the start of the text.
//
// The upstream library uses the function of the language of the scripts, which
// reads the number of the text and stops at the first character that is not
// part of it. The radix is ten, unless the text begins with the sign of a
// number of sixteen.
func parseInt(s string) (int, bool) {
	text := strings.TrimLeftFunc(s, func(r rune) bool {
		return r == '\uFEFF' || unicode.IsSpace(r)
	})

	negative := false
	if text != "" && (text[0] == '+' || text[0] == '-') {
		negative = text[0] == '-'
		text = text[1:]
	}

	radix := 10
	if len(text) > 1 && text[0] == '0' && (text[1] == 'x' || text[1] == 'X') {
		radix = 16
		text = text[2:]
	}

	end := 0
	for end < len(text) {
		digit := digitOf(text[end])
		if digit >= radix {
			break
		}
		end++
	}
	if end == 0 {
		return 0, false
	}

	value, err := strconv.ParseInt(text[:end], radix, 64)
	if err != nil {
		return 0, false
	}
	if negative {
		value = -value
	}
	if value > parseIntMax || value < parseIntMin {
		return 0, false
	}
	return int(value), true
}

const (
	parseIntMax = int64(^uint(0) >> 1)
	parseIntMin = -parseIntMax - 1
)

// digitOf reads the value of a digit of the text.
func digitOf(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'z':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'Z':
		return int(c-'A') + 10
	default:
		return 99
	}
}

// number reads the number of the text.
//
// The upstream library uses the function of the language of the scripts, which
// reads the whole text and answers nothing when the text holds no number.
func number(s string) (float64, bool) {
	text := trim(s)
	if text == "" {
		return 0, true
	}

	switch text {
	case "Infinity", "+Infinity":
		return math.Inf(1), true
	case "-Infinity":
		return math.Inf(-1), true
	}

	if len(text) > 2 && text[0] == '0' && (text[1] == 'x' || text[1] == 'X') {
		value, err := strconv.ParseUint(text[2:], 16, 64)
		if err != nil {
			return math.NaN(), false
		}
		return float64(value), true
	}

	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return math.NaN(), false
	}
	return value, true
}

// cleanupTitle removes the name of the site from the end of the title.
//
// The upstream library removes it with a regular expression, and the port
// builds the same one, because the name of the site may hold characters that
// mean something else in a regular expression.
func cleanupTitle(title, siteName string) string {
	title = trim(title)
	if siteName == "" {
		return title
	}

	siteName = trim(siteName)
	pattern := regexp.MustCompile(`^(.+?)\s?[\-|:・]\s?` + regexp.QuoteMeta(siteName) + `$`)

	if match := pattern.FindStringSubmatch(title); match != nil {
		return match[1]
	}
	return title
}

// EncodeURIComponent encodes a value the way the language of the scripts
// encodes it.
//
// The standard library of Go escapes the characters that the language of the
// scripts keeps, and it writes a space as a plus, so the port writes the
// escape of every one of them itself.
func EncodeURIComponent(s string) string {
	return encodeURIComponent(s)
}

// encodeURIComponent encodes a value the way the language of the scripts
// encodes it.
func encodeURIComponent(s string) string {
	const safe = "-_.!~*'()"

	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			strings.IndexByte(safe, c) >= 0 {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}
