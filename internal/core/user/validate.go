/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// The patterns and the bounds of the upstream schemas
// (packages/backend/src/models/User.ts).
var (
	// localUsernamePattern matches `^\w{1,20}$`.
	localUsernamePattern = regexp.MustCompile(`^\w{1,20}$`)
)

// ValidateLocalUsername reports whether the username is a valid local
// username.
//
// The upstream schema allows one to twenty word characters, that is letters,
// digits and the underscore.
func ValidateLocalUsername(username string) bool {
	return localUsernamePattern.MatchString(username)
}

// ValidatePassword reports whether the password is acceptable.
//
// The upstream schema only demands a password of at least one character.
func ValidatePassword(password string) bool {
	return utf8.RuneCountInString(password) >= 1
}

// StripControlCharacters removes the control characters and the bidirectional
// characters out of a display name.
//
// The upstream backend stores the name as it is given to it, and a name that
// holds U+202E (the right-to-left override) turns the text that follows it
// upside down. The port strips these characters out of every name it writes,
// whoever wrote it: the account of the instance, and the account of another
// instance that the federation brought in.
//
// The characters that are stripped are the ones of the range U+0000 to
// U+001F, the ones of the range U+202A to U+202E, and the ones of the range
// U+2066 to U+2069.
func StripControlCharacters(name string) string {
	var out strings.Builder
	out.Grow(len(name))

	for i := 0; i < len(name); {
		char, size := utf8.DecodeRuneInString(name[i:])
		if !isStrippedCharacter(char) {
			out.WriteString(name[i : i+size])
		}
		i += size
	}

	return out.String()
}

// isStrippedCharacter reports whether the character is one of the characters
// that StripControlCharacters removes.
//
// The ranges are the ones of the control characters of the standard of Unicode
// and of the characters that write the direction of the text.
func isStrippedCharacter(char rune) bool {
	switch {
	case char <= 0x001F:
		return true
	case char >= 0x202A && char <= 0x202E:
		return true
	case char >= 0x2066 && char <= 0x2069:
		return true
	}

	return false
}
