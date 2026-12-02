/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notification

import (
	"context"
	"log/slog"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// NoteTargets describes the accounts a new note is about.
type NoteTargets struct {
	// Mentions names the accounts the text of the note mentions.
	Mentions []string
	// ReplyUserID is the author of the note the new note replies to.
	ReplyUserID string
	// RenoteUserID is the author of the note the new note renotes.
	RenoteUserID string
	// TargetNoteID is the note the new note renotes.
	TargetNoteID string
	// IsQuote tells whether the new note holds content of its own.
	IsQuote bool
	// Visibility is the visibility of the new note.
	Visibility string
	// VisibleUserIDs names the accounts the note is only for.
	VisibleUserIDs []string
}

// NotifyNote makes the notifications of a new note.
//
// The rules are the ones of the upstream NoteCreateService, which keeps the
// notifications of a note in a queue: a note that mentions an account and
// replies to it brings a notification of the reply, not one of the mention.
//
// An account that cannot be told does not keep the accounts after it from
// hearing of the note: see the loop below.
func (s *Service) NotifyNote(ctx context.Context, noteID string, authorID string, targets NoteTargets) error {
	var order []string
	queue := map[string]string{}

	push := func(notifieeID, reason string) {
		// An account is not notified about its own note.
		if notifieeID == "" || notifieeID == authorID {
			return
		}

		if _, ok := queue[notifieeID]; !ok {
			order = append(order, notifieeID)
			queue[notifieeID] = reason
			return
		}

		// A note that mentions an account and replies to it brings a
		// notification of the reply.
		if reason != "mention" {
			queue[notifieeID] = reason
		}
	}

	for _, id := range targets.Mentions {
		push(id, "mention")
	}
	if targets.ReplyUserID != "" {
		push(targets.ReplyUserID, "reply")
	}
	if targets.RenoteUserID != "" {
		reason := "renote"
		if targets.IsQuote {
			reason = "quote"
		}
		push(targets.RenoteUserID, reason)
	}

	visible := visibleUsers(targets)

	var first error

	for _, notifieeID := range order {
		reason := queue[notifieeID]

		if visible != nil && !visible[notifieeID] {
			continue
		}

		n := sqlc.Notification{
			Type:       reason,
			NotifierID: authorID,
			NoteID:     noteID,
		}
		if reason == "renote" {
			n.TargetNoteID = targets.TargetNoteID
		}

		// An account that cannot be told is a notice in the log rather
		// than the end of the loop. The notifications of a note are told
		// apart: one account whose profile cannot be read, or whose mute
		// cannot be asked, is one account that hears nothing, and the
		// accounts after it in the list hear of the note all the same. The
		// first failure is answered as well, so that the step that tells
		// the accounts about the note may say that it did not finish.
		if err := s.Create(ctx, notifieeID, n); err != nil {
			slog.Default().Warn("a note was not told to an account it is about",
				"account", notifieeID, "note", noteID, "reason", reason, "error", err)
			if first == nil {
				first = err
			}
		}
	}

	return first
}

// visibleUsers returns the accounts that may see the note.
//
// A nil map means that every account may see it.
//
// The rules are the ones of the upstream NoteCreateService.
func visibleUsers(targets NoteTargets) map[string]bool {
	switch targets.Visibility {
	case "public", "home":
		return nil
	case "specified":
		out := map[string]bool{}
		for _, id := range targets.VisibleUserIDs {
			out[id] = true
		}
		return out
	case "followers":
		// The upstream implementation does not narrow the notifications of a
		// note that only the followers of the author may see.
		return nil
	default:
		return map[string]bool{}
	}
}
