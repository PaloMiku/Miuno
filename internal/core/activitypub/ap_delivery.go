/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
)

// DeliverNote delivers the activity of a note of the instance.
//
// The upstream backend delivers the activity of a note to the accounts that
// the note mentions, to the account that wrote the note that it answers or
// that it renotes, and to the followers of the account that wrote it.
//
// The upstream backend delivers the activity of a note only when the account
// that wrote it lives on this instance, and only when the note does not stay
// on this instance.
//
// Source: packages/backend/src/core/NoteCreateService.ts
func (d *Deliverer) DeliverNote(ctx context.Context, authorID string, activity IObject, targets []*RemoteAccount, visibility string) error {
	if d == nil || d.Manager == nil {
		return newAPError("the manager of the delivery is missing")
	}

	manager := d.Manager.createManager(authorID, activity)

	// The upstream backend delivers the activity of the note to the accounts
	// that the note mentions, and to the account that wrote the note that it
	// answers or that it renotes.
	for _, target := range targets {
		manager.AddDirectRecipe(target)
	}

	// The upstream backend delivers the activity of the note to the followers
	// of the account that wrote it, when the note is public, for the home of
	// the account, or for its followers alone.
	switch visibility {
	case "public", "home", "followers":
		manager.AddFollowersRecipe()
	}

	return manager.Execute(ctx)
}
