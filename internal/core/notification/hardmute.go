/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notification

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/keyword"
	"github.com/PaloMiku/miuno/internal/mid"
)

// hardWordMuteTargetTypes are the notifications whose note content is checked
// against the hard-muted words of the receiver.
var hardWordMuteTargetTypes = map[string]bool{
	"reply":     true,
	"mention":   true,
	"quote":     true,
	"note":      true,
	"pollEnded": true,
}

// hardMuteEntry is one parsed entry of the hard-muted words of an account.
type hardMuteEntry struct {
	regex    *regexp.Regexp
	keywords []string
	isList   bool
}

// muteWordPattern matches a muted word that is a regular expression.
var muteWordPattern = regexp.MustCompile(`^/(.+)/(.*)$`)

// isHardMutedNotification reports whether a notification points at a note that
// the receiver hard-muted.
func (s *Service) isHardMutedNotification(ctx context.Context, notifieeID string, raw []byte, n sqlc.Notification) (bool, error) {
	if !hardWordMuteTargetTypes[n.Type] || n.NoteID == "" || len(raw) == 0 {
		return false, nil
	}

	entries := parseHardMutedWords(raw)
	if len(entries) == 0 {
		return false, nil
	}

	note, err := s.noteByID(ctx, n.NoteID)
	if err != nil {
		return false, err
	}
	if note == nil {
		return false, nil
	}

	appear := note
	if isPureRenote(note) && note.RenoteID != nil {
		renoted, err := s.noteByID(ctx, *note.RenoteID)
		if err != nil {
			return false, err
		}
		if renoted != nil {
			appear = renoted
		}
	}

	// A notification about the receiver's own note is never muted.
	if appear.UserID == notifieeID {
		return false, nil
	}

	notes := []*sqlc.Note{appear}
	if appear.ReplyID != nil {
		reply, err := s.noteByID(ctx, *appear.ReplyID)
		if err != nil {
			return false, err
		}
		if reply != nil {
			notes = append(notes, reply)
		}
	}
	if appear.RenoteID != nil {
		renote, err := s.noteByID(ctx, *appear.RenoteID)
		if err != nil {
			return false, err
		}
		if renote != nil {
			notes = append(notes, renote)
		}
	}

	for _, candidate := range notes {
		if !checkHardMutedWords(candidate, notifieeID, entries) {
			continue
		}

		visible, err := s.noteContentVisibleFor(ctx, candidate, notifieeID)
		if err != nil {
			return false, err
		}
		if visible {
			return true, nil
		}
	}

	return false, nil
}

// noteContentVisibleFor reports whether the receiver may read the content of a
// note, accounting for the time-based visibility settings of its author.
func (s *Service) noteContentVisibleFor(ctx context.Context, n *sqlc.Note, notifieeID string) (bool, error) {
	if n.UserID == notifieeID {
		return true, nil
	}

	author, err := user.NewService(s.pool, s.queries, s.cfg).FindByID(ctx, n.UserID)
	if err != nil {
		return false, err
	}
	if author == nil {
		return false, nil
	}

	createdAt, err := mid.ParseAID(n.ID)
	if err != nil {
		return false, nil
	}

	now := time.Now()
	if author.MakeNotesHiddenBefore != nil &&
		shouldHideNoteByTime(int(*author.MakeNotesHiddenBefore), createdAt, now) {
		return false, nil
	}

	visibility := n.Visibility
	if (visibility == "public" || visibility == "home") &&
		author.MakeNotesFollowersOnlyBefore != nil &&
		shouldHideNoteByTime(int(*author.MakeNotesFollowersOnlyBefore), createdAt, now) {
		visibility = "followers"
	}

	adjusted := *n
	adjusted.Visibility = visibility
	return notequery.VisibleForMeByID(ctx, s.queries, &adjusted, notifieeID)
}

// shouldHideNoteByTime reports whether a note is hidden by a time limit.
func shouldHideNoteByTime(hiddenBefore int, createdAt, now time.Time) bool {
	if hiddenBefore <= 0 {
		elapsed := now.Sub(createdAt).Seconds()
		return elapsed >= float64(-hiddenBefore)
	}
	return createdAt.Unix() <= int64(hiddenBefore)
}

// parseHardMutedWords reads the hard-muted words of a profile into matchers.
func parseHardMutedWords(raw []byte) []hardMuteEntry {
	var values []json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil
	}

	entries := make([]hardMuteEntry, 0, len(values))
	for _, value := range values {
		var expression string
		if err := json.Unmarshal(value, &expression); err == nil {
			match := muteWordPattern.FindStringSubmatch(expression)
			if match == nil {
				continue
			}
			re, err := keyword.Compile(match[1], match[2])
			if err != nil {
				continue
			}
			entries = append(entries, hardMuteEntry{regex: re})
			continue
		}

		var words []string
		if err := json.Unmarshal(value, &words); err != nil {
			continue
		}
		cleaned := make([]string, 0, len(words))
		for _, word := range words {
			if word != "" {
				cleaned = append(cleaned, word)
			}
		}
		if len(cleaned) > 0 {
			entries = append(entries, hardMuteEntry{keywords: cleaned, isList: true})
		}
	}
	return entries
}

// checkHardMutedWords reports whether the note matches the hard-muted words.
func checkHardMutedWords(n *sqlc.Note, notifieeID string, entries []hardMuteEntry) bool {
	if n.UserID == notifieeID {
		return false
	}

	cw := ""
	if n.CW != nil {
		cw = *n.CW
	}
	text := ""
	if n.Text != nil {
		text = *n.Text
	}
	content := strings.TrimSpace(cw + "\n" + text)
	if content == "" {
		return false
	}

	for _, entry := range entries {
		if entry.isList {
			matched := true
			for _, word := range entry.keywords {
				if !strings.Contains(content, word) {
					matched = false
					break
				}
			}
			if matched {
				return true
			}
			continue
		}
		if entry.regex != nil && entry.regex.MatchString(content) {
			return true
		}
	}
	return false
}

// isPureRenote reports whether the note is a renote without any content of
// its own.
func isPureRenote(n *sqlc.Note) bool {
	return n.RenoteID != nil && !isQuote(n)
}

// isQuote reports whether the note holds content of its own.
func isQuote(n *sqlc.Note) bool {
	return n.Text != nil || n.ReplyID != nil || n.CW != nil || n.HasPoll || len(n.FileIDs) > 0
}
