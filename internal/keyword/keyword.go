/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package keyword matches the words an instance forbids.
//
// The upstream implementation calls this isKeyWordIncluded
// (packages/backend/src/core/UtilityService.ts). A keyword that looks like
// `/pattern/flags` is a regular expression, every other keyword is a list of
// words that must all appear in the text.
package keyword

import (
	"regexp"
	"strings"
)

// pattern matches a keyword that holds a regular expression.
var pattern = regexp.MustCompile(`^/(.+)/(.*)$`)

// Included reports whether the text contains one of the keywords.
func Included(text string, keywords []string) bool {
	if len(keywords) == 0 || text == "" {
		return false
	}

	for _, filter := range keywords {
		if match := pattern.FindStringSubmatch(filter); match != nil {
			re, err := compile(match[1], match[2])
			if err != nil {
				continue
			}
			if re.MatchString(text) {
				return true
			}
			continue
		}

		matched := true
		for _, word := range strings.Split(filter, " ") {
			if !strings.Contains(text, word) {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}

	return false
}

// Compile compiles a pattern with the flags of the upstream RE2 package.
//
// The flags of the upstream RE2 package are the ones Go supports as well.
func Compile(pattern, flags string) (*regexp.Regexp, error) {
	var prefix strings.Builder
	for _, flag := range flags {
		switch flag {
		case 'i', 'm', 's', 'U':
			prefix.WriteRune(flag)
		}
	}
	if prefix.Len() > 0 {
		pattern = "(?" + prefix.String() + ")" + pattern
	}
	return regexp.Compile(pattern)
}

// compile compiles a keyword that holds a regular expression.
//
// The flags of the upstream RE2 package are the ones Go supports as well.
func compile(pattern, flags string) (*regexp.Regexp, error) {
	return Compile(pattern, flags)
}
