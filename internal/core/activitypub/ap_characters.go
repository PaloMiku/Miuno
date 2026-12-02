/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"regexp"
	"strings"
)

// The expression that reads the characters of a text the way the library
// `stringz` of the upstream backend reads them.
//
// The upstream backend cuts a text off with the function `substring` of the
// library `stringz`, which splits a text with the expression of the library
// `char-regex`, and the expression of it is the one of the library `lodash`
// that counts the characters of a text.
//
// The expression of the library `char-regex` is written for the runtime of
// JavaScript, and it counts the characters of a text the way the standard of
// the emojis counts them:
//
//   - a character that stands outside of the plane of the basic multilingual
//     plane and the marks that follow it are one character;
//   - a pair of the characters of the flags of the regions is one character;
//   - the characters that are joined with the joiner of the zero width space
//     are one character;
//   - the flag of Wales and the flags of the other regions that are written
//     with the tags of them are one character.
//
// The port holds the expression of it, and the port splits the texts with it
// the same way.
//
// Source: packages/backend/src/misc/truncate.ts
var charRegexp = regexp.MustCompile(
	`\x{1F3F4}\x{E0067}\x{E0062}\x{E0073}\x{E0063}\x{E0074}\x{E007F}` +
		`|[\x{1F3FB}-\x{1F3FF}]` +
		`|(?:[^\x{10000}-\x{10FFFF}][\x{0300}-\x{036F}\x{FE20}-\x{FE2F}\x{20D0}-\x{20FF}\x{1AB0}-\x{1AFF}\x{1DC0}-\x{1DFF}]?` +
		`|[\x{0300}-\x{036F}\x{FE20}-\x{FE2F}\x{20D0}-\x{20FF}\x{1AB0}-\x{1AFF}\x{1DC0}-\x{1DFF}]` +
		`|(?:[\x{1F1E6}-\x{1F1FF}]{2})` +
		`|[\x{10000}-\x{10FFFF}]` +
		`|[\x{1F469}\x{1F3FB}\x{200D}\x{1F3F3}])` +
		`[\x{FE0E}\x{FE0F}]?` +
		`(?:[\x{0300}-\x{036F}\x{FE20}-\x{FE2F}\x{20D0}-\x{20FF}\x{1AB0}-\x{1AFF}\x{1DC0}-\x{1DFF}]` +
		`|[\x{1F3FB}-\x{1F3FF}])?` +
		`(?:\x{200D}(?:[^\x{10000}-\x{10FFFF}]|(?:[\x{1F1E6}-\x{1F1FF}]{2})|[\x{10000}-\x{10FFFF}])` +
		`[\x{FE0E}\x{FE0F}]?` +
		`(?:[\x{0300}-\x{036F}\x{FE20}-\x{FE2F}\x{20D0}-\x{20FF}\x{1AB0}-\x{1AFF}\x{1DC0}-\x{1DFF}]` +
		`|[\x{1F3FB}-\x{1F3FF}])?)*`,
)

// splitCharacters splits a text into the characters of it, the way the
// library `stringz` of the upstream backend splits it.
//
// The upstream backend splits a text with the expression of the library
// `char-regex`, and the expression of it counts the characters of the text
// the way the standard of the emojis counts them.
//
// Source: packages/backend/src/misc/truncate.ts
func splitCharacters(text string) []string {
	if text == "" {
		return nil
	}

	return charRegexp.FindAllString(text, -1)
}

// truncateCharacters cuts a text off after the given number of the
// characters of it.
//
// The upstream backend cuts a text off with the function `substring` of the
// library `stringz`, which cuts it off after the number of the characters of
// it that the library counts.
//
// Source: packages/backend/src/misc/truncate.ts
func truncateCharacters(text string, size int) string {
	if text == "" {
		return text
	}

	characters := splitCharacters(text)
	if len(characters) <= size {
		return text
	}
	if size <= 0 {
		return ""
	}

	return strings.Join(characters[:size], "")
}
