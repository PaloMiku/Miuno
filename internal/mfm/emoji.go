/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package mfm

import (
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

// The variation selectors that the expression of the emoji of the upstream
// reads.
const (
	// variationSelector15 is the variation selector that asks for the text
	// presentation of a character, which the expression of the upstream
	// refuses.
	variationSelector15 = "︎"

	// variationSelector16 is the variation selector that asks for the
	// emoji presentation of a character.
	variationSelector16 = "️"
)

// emojiStep is one step of a branch of the expression of the emoji.
type emojiStep struct {
	// pattern is the expression of the step, which is empty when the step
	// holds the mark of a refusal.
	pattern *regexp.Regexp

	// refusal tells that the step refuses the match when the variation
	// selector 15 stands where the step begins.
	refusal bool
}

// emojiMatcher reads the emoji of a text.
//
// The upstream backend reads the emoji of a note with the expression
// `emojiRegex` of the package `@misskey-dev/emoji-data` 17.0.3, and the
// library `mfm-js` 0.27.0 uses that very expression in its rule
// `unicodeEmoji`. The port reads the emoji with the same branches, in the
// same order, because the engine of the upstream takes the first branch that
// matches.
//
// Source: packages/backend/src/core/MfmService.ts
type emojiMatcher struct {
	// steps are the steps of the branches of the expression of the
	// upstream, in the order of the upstream.
	steps [][]emojiStep
}

var (
	emojiMatcherOnce  sync.Once
	emojiMatcherValue *emojiMatcher
)

// theEmojiMatcher is the reader of the emoji of a text, which is built once,
// because the expression of the emoji is long.
func theEmojiMatcher() *emojiMatcher {
	emojiMatcherOnce.Do(func() {
		matcher := &emojiMatcher{
			steps: make([][]emojiStep, 0, len(emojiBranches)),
		}
		for _, branch := range emojiBranches {
			steps := make([]emojiStep, 0, len(branch.parts))
			for _, part := range branch.parts {
				if part.refusal {
					steps = append(steps, emojiStep{refusal: true})
					continue
				}
				steps = append(steps, emojiStep{
					pattern: regexp.MustCompile(`^(?:` + part.text + `)`),
				})
			}
			matcher.steps = append(matcher.steps, steps)
		}
		emojiMatcherValue = matcher
	})
	return emojiMatcherValue
}

// matchEmoji reads the run of characters that the expression of the emoji
// matches at the beginning of a text.
//
// The second return value tells whether there was an emoji at all. When
// there is none, the caller reads the character as a text of its own.
//
// The rule of the library `mfm-js` is that the expression of the emoji is
// anchored at the place of the text. The variation selector 16 alone
// matches the expression, but the rule of the library turns it back into a
// text; the reader of the parser keeps the same place of the text.
//
// Source: packages/backend/src/core/MfmService.ts
func matchEmoji(input string) (string, bool) {
	if input == "" {
		return "", false
	}

	if !mayBeginEmoji(input) {
		return "", false
	}

	matcher := theEmojiMatcher()

	for _, steps := range matcher.steps {
		matched, ok := matchEmojiSteps(steps, input)
		if !ok || matched == "" {
			continue
		}

		return matched, true
	}

	return "", false
}

// IsUnicodeEmoji reports whether the whole text is one Unicode emoji sequence.
//
// The expression of the emoji of the upstream matches a sequence of characters
// that forms an emoji, and a text that holds ordinary characters beside an
// emoji is not an emoji of a reaction.
func IsUnicodeEmoji(text string) bool {
	if text == "" {
		return false
	}
	matched, ok := matchEmoji(text)
	return ok && matched == text
}

// mayBeginEmoji reports whether an emoji may stand at the beginning of a
// text.
//
// The expression of the emoji of the upstream begins with a character that
// stands above U+0080, and the only characters of the ASCII that begin one
// of its branches are the hash, the star and the digits, which begin a
// keycap. The port therefore does not try the branches of the expression
// when the text begins with a character of the ASCII that cannot begin one,
// which keeps the reading of a note that holds no emoji fast.
//
// The rule is the one of the expression `emojiRegex` of the package
// `@misskey-dev/emoji-data` 17.0.3.
//
// Source: packages/backend/src/core/MfmService.ts
func mayBeginEmoji(input string) bool {
	first, _ := utf8.DecodeRuneInString(input)
	if first >= utf8.RuneSelf {
		return true
	}

	switch {
	case first == '#', first == '*':
		return true
	case first >= '0' && first <= '9':
		return true
	}

	return false
}

// matchEmojiSteps reads the emoji that the steps of one branch match.
func matchEmojiSteps(steps []emojiStep, input string) (string, bool) {
	var matched strings.Builder
	position := 0

	for _, step := range steps {
		if step.refusal {
			// The branch of the upstream refuses the match when the
			// variation selector 15 stands where the mark of the refusal
			// is, because the upstream expression holds the negative
			// lookahead `(?!︎)` there.
			if strings.HasPrefix(input[position:], variationSelector15) {
				return "", false
			}
			continue
		}

		// The step may match nothing, because the upstream expression holds
		// the optional parts of the emoji with the mark of the question
		// mark. The step that matches nothing does not end the branch, but
		// the step that does not match at all ends it.
		found := step.pattern.FindStringIndex(input[position:])
		if found == nil {
			return "", false
		}
		if found[0] != 0 {
			return "", false
		}
		matched.WriteString(input[position+found[0] : position+found[1]])
		position += found[1] - found[0]
	}

	return matched.String(), true
}
