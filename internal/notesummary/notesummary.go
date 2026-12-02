/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package notesummary writes the summary of a note.
//
// The upstream backend writes it in the misc/get-note-summary, and it uses it
// to shorten the notifications that it sends to the browser.
package notesummary

import (
	"fmt"
	"strings"
)

// Summary returns the summary of a packed note.
//
// The rules are the ones of the upstream misc/get-note-summary: the summary
// holds the text of the note or the warning of it, the number of the files
// that it holds, the vote of it and the notes that it answers and that it
// quotes.
func Summary(note map[string]any) string {
	if note == nil {
		return ""
	}

	if deleted, _ := note["deletedAt"].(string); deleted != "" {
		return "(❌⛔)"
	}
	if hidden, _ := note["isHidden"].(bool); hidden {
		return "(⛔)"
	}

	summary := ""
	if warning, _ := note["cw"].(string); warning != "" {
		summary += warning
	} else {
		text, _ := note["text"].(string)
		summary += text
	}

	if files, ok := note["files"].([]any); ok && len(files) != 0 {
		summary += fmt.Sprintf(" (📎%d)", len(files))
	}
	if _, ok := note["poll"].(map[string]any); ok {
		summary += " (📊)"
	}

	if replyID, _ := note["replyId"].(string); replyID != "" {
		if reply, ok := note["reply"].(map[string]any); ok && reply != nil {
			summary += "\n\nRE: " + Summary(reply)
		} else {
			summary += "\n\nRE: ..."
		}
	}

	if renoteID, _ := note["renoteId"].(string); renoteID != "" {
		if renote, ok := note["renote"].(map[string]any); ok && renote != nil {
			summary += "\n\nRN: " + Summary(renote)
		} else {
			summary += "\n\nRN: ..."
		}
	}

	return strings.TrimSpace(summary)
}
