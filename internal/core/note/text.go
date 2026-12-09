/*
 * SPDX-FileCopyrightText: Miuno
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

// normalizeTag renders a hashtag the way the upstream implementation stores
// it.
func normalizeTag(tag string) string {
	return mfm.NormalizeTag(tag)
}
