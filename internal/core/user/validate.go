/*
 * SPDX-FileCopyrightText: misskey-go contributors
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
	// birthdayPattern matches `^\d{4}-\d{2}-\d{2}$`.
	birthdayPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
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

// ValidateName reports whether the display name is acceptable.
//
// The upstream schema allows one to fifty characters.
//
// The name that is judged is the name without the control characters and the
// bidirectional characters, because the port strips them out of the name
// before it writes it down.
func ValidateName(name string) bool {
	n := utf8.RuneCountInString(StripControlCharacters(name))
	return n >= 1 && n <= 50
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

// ValidateDescription reports whether the profile description is acceptable.
//
// The upstream schema allows one to fifteen hundred characters.
func ValidateDescription(description string) bool {
	n := utf8.RuneCountInString(description)
	return n >= 1 && n <= 1500
}

// ValidateFollowedMessage reports whether the followed message is acceptable.
//
// The upstream schema allows one to two hundred and fifty six characters.
func ValidateFollowedMessage(message string) bool {
	n := utf8.RuneCountInString(message)
	return n >= 1 && n <= 256
}

// ValidateLocation reports whether the location is acceptable.
//
// The upstream schema allows one to fifty characters.
func ValidateLocation(location string) bool {
	n := utf8.RuneCountInString(location)
	return n >= 1 && n <= 50
}

// ValidateBirthday reports whether the birthday is acceptable.
//
// The upstream schema demands the `YYYY-MM-DD` shape, but does not check
// whether the date exists.
func ValidateBirthday(birthday string) bool {
	return birthdayPattern.MatchString(birthday)
}
