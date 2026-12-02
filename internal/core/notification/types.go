/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notification

import "github.com/PaloMiku/miuno/internal/core/user"

// Types is the kinds of the notifications the upstream backend knows.
//
// The list is the one of the upstream types.ts, which the misskey-js library
// keeps in step with.
var Types = []string{
	"note",
	"follow",
	"mention",
	"reply",
	"renote",
	"quote",
	"reaction",
	"pollEnded",
	"scheduledNotePosted",
	"scheduledNotePostFailed",
	"receiveFollowRequest",
	"followRequestAccepted",
	"roleAssigned",
	"achievementEarned",
	"exportCompleted",
	"login",
	"createToken",
	"app",
	"test",
	"chatRoomInvitationReceived",
	// The ticket kind is the port's own: the upstream backend has no ticket,
	// so it is not in the list of the upstream types.ts.
	"ticket",
}

// FilterReceiveConfig removes preferences for notification types the
// instance does not emit.
func FilterReceiveConfig(config map[string]any) map[string]any {
	config = user.NormalizeNotificationReceiveConfig(config)
	supported := make(map[string]bool, len(Types))
	for _, name := range Types {
		supported[name] = true
	}

	out := make(map[string]any, len(config))
	for name, value := range config {
		if supported[name] {
			out[name] = value
		}
	}
	return out
}

// GroupedTypes are the kinds of the notifications the grouped list holds.
//
// The grouped list holds the kinds of the ordinary list and the two kinds that
// hold more than one account.
var GroupedTypes = append(append([]string{}, Types...), "reaction:grouped", "renote:grouped")

// ObsoleteTypes are the kinds the upstream backend no longer makes.
//
// The endpoints still accept them, so that the clients of the older versions
// keep working.
var ObsoleteTypes = []string{
	"pollVote",
	"groupInvited",
}

// noteTypes are the kinds of the notifications that point at a note.
var noteTypes = map[string]bool{
	"note":                true,
	"mention":             true,
	"reply":               true,
	"renote":              true,
	"quote":               true,
	"reaction":            true,
	"pollEnded":           true,
	"scheduledNotePosted": true,
	"reaction:grouped":    true,
	"renote:grouped":      true,
}
