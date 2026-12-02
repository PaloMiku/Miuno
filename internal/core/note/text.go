/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package note

import (
	"github.com/PaloMiku/miuno/internal/mfm"
)

// The limits of the upstream implementation
// (packages/backend/src/const.ts).
const (
	// MaxNoteTextLength is the longest text a client may send.
	MaxNoteTextLength = 3000
	// DBMaxNoteTextLength is the longest text the database may hold.
	DBMaxNoteTextLength = 8192
	// MaxNoteTags is the number of hashtags a note may hold.
	MaxNoteTags = 32
	// MaxTagLength is the longest hashtag a note may hold.
	MaxTagLength = 128
	// MaxPollChoices is the number of choices a poll may hold.
	MaxPollChoices = 10
	// MinPollChoices is the number of choices a poll needs.
	MinPollChoices = 2
	// MaxPollChoiceLength is the longest text of a choice of a poll.
	MaxPollChoiceLength = 50
)

// Mention is an account a text mentions.
//
// The upstream implementation answers with the user name and the host of the
// mention, and the host is null when the text names no instance.
//
// Source: packages/backend/src/misc/extract-mentions.ts
type Mention struct {
	// Username is the name of the account, in the case the text wrote it in.
	Username string
	// Host is the instance the account lives on, and it is empty when the
	// text names none.
	Host string
}

// ExtractMentions returns the accounts a text mentions.
//
// The mentions are the ones the parser of MFM reads, the way the upstream
// implementation reads them out of the tree of the text
// (packages/backend/src/misc/extract-mentions.ts): a mention that stands
// inside a word, such as the name of the instance of an address of a mail,
// is no mention of an account.
//
// The mentions keep the case they were written with, the way the upstream
// implementation does. A mention keeps the host it was written with, because
// `@name@host` names the account of that instance and not the account of this
// instance that carries the same name.
func ExtractMentions(text string) []Mention {
	var out []Mention
	seen := map[Mention]bool{}
	mfm.Walk(mfm.Parse(text), func(node mfm.Node) {
		if node.Kind != mfm.KindMention {
			return
		}
		mention := Mention{Username: node.Username, Host: node.Host}
		if mention.Username == "" || seen[mention] {
			return
		}
		seen[mention] = true
		out = append(out, mention)
	})
	return out
}

// ExtractHashtags returns the hashtags of a text.
func ExtractHashtags(text string) []string {
	return mfm.ExtractHashtags(text)
}

// ExtractEmojis returns the custom emojis of a text.
func ExtractEmojis(text string) []string {
	return mfm.ExtractEmojis(text)
}

// normalizeTag renders a hashtag the way the upstream implementation stores
// it.
func normalizeTag(tag string) string {
	return mfm.NormalizeTag(tag)
}
