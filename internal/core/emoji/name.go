/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package emoji

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// NormalizeName returns the name of a custom emoji in the form the instance
// keeps it in.
//
// The upstream backend writes the name of an emoji in the form of the
// normalization NFC, so that two names that look the same are the same name.
//
// The rules are the ones of the upstream backend, which normalizes the name,
// the category and the aliases of an emoji before it writes them down.
func NormalizeName(name string) string {
	return norm.NFC.String(name)
}

// NormalizeCategory returns the category of a custom emoji in the form the
// instance keeps it in.
//
// A category that is not there stays as it is.
func NormalizeCategory(category *string) *string {
	if category == nil {
		return nil
	}
	normalized := NormalizeName(*category)
	return &normalized
}

// NormalizeAliases returns the aliases of a custom emoji in the form the
// instance keeps them in.
func NormalizeAliases(aliases []string) []string {
	if aliases == nil {
		return nil
	}
	out := make([]string, 0, len(aliases))
	for _, alias := range aliases {
		out = append(out, NormalizeName(alias))
	}
	return out
}

// ValidName tells whether the name of a custom emoji is a name the instance
// accepts.
//
// The rules are the ones of the upstream param definition of the endpoints of
// the custom emojis: the name holds letters, digits and marks of any script,
// and the three characters that the names of the custom emojis of the upstream
// backend use beside them.
//
// Source: packages/backend/src/server/api/endpoints/admin/emoji/add.ts
func ValidName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		switch {
		case unicode.IsLetter(r), unicode.IsNumber(r), unicode.IsMark(r):
		case r == '_', r == '+', r == '-':
		default:
			return false
		}
	}
	return true
}

// NameRule describes the names the instance accepts.
//
// It is the text that the answer of the instance carries when a name is
// refused, so that the caller knows what a name may hold.
const NameRule = "A name may hold letters, digits and marks of any script, and the characters _ + -."

// InvalidNameError renders the refusal of a name that is not a name.
//
// The upstream backend refuses such a name with the error of an invalid
// parameter, but the port names the rule of the name in the answer, so that
// the caller does not have to guess it.
func InvalidNameError() error {
	return &NameError{Message: "The name of the emoji is not a name the instance accepts. " + NameRule}
}

// NameError is the error of a name that the instance does not accept.
type NameError struct {
	// Message is the human readable description of the error.
	Message string
}

// Error implements the error interface.
func (e *NameError) Error() string { return e.Message }

// AliasesOf returns the aliases of a custom emoji in the form the instance
// keeps them in, and refuses an alias that is not a name.
//
// The upstream backend refuses an alias that is not a name of an emoji, and
// the port does the same.
func AliasesOf(aliases []string) ([]string, error) {
	out := make([]string, 0, len(aliases))
	for _, alias := range aliases {
		normalized := NormalizeName(alias)
		if !ValidName(normalized) {
			return nil, InvalidNameError()
		}
		out = append(out, normalized)
	}
	return out, nil
}

// TrimName trims the spaces around a name.
//
// The upstream backend writes the name of an emoji as it is given, but a name
// that holds a space at its end is a name that no client may write down, so
// the port trims it.
func TrimName(name string) string {
	return strings.TrimSpace(name)
}

// CanonicalName trims and normalizes a name and refuses one the instance does
// not accept.
//
// Every entry that takes a name of an emoji uses this rule, so that the
// administration, the import and the federation accept and keep the same
// names.
func CanonicalName(name string) (string, error) {
	name = NormalizeName(TrimName(name))
	if !ValidName(name) {
		return "", InvalidNameError()
	}
	return name, nil
}
