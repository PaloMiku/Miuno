/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notification

import (
	"context"
	"sync"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The state of the instance that the notifications share.

// The packer of the notes that the notifications of an instance point at.
//
// The packers are kept per pool of the database rather than in one variable of
// the package, because a process may hold more than one instance of the port:
// the tests of it give every test an instance of its own and run them at the
// same time, and one variable would be the packer of whichever test set it
// last.
var (
	packerMu             sync.RWMutex
	notePacker           = map[*db.Pool]NotePacker{}
	chatInvitationPacker = map[*db.Pool]ChatInvitationPacker{}
)

// ChatInvitationPacker packs the invitation a chat notification points at.
//
// The chat package takes this shape, so that the notifications do not import
// the chat and the chat may write the notifications of an invitation.
type ChatInvitationPacker interface {
	PackInvitation(ctx context.Context, invitationID string, me *sqlc.User) (map[string]any, error)
}

// SetChatInvitationPacker sets the packer of the chat invitations.
func SetChatInvitationPacker(pool *db.Pool, packer ChatInvitationPacker) {
	packerMu.Lock()
	defer packerMu.Unlock()

	chatInvitationPacker[pool] = packer
}

// currentChatInvitationPacker returns the packer of the chat invitations.
func currentChatInvitationPacker(pool *db.Pool) ChatInvitationPacker {
	packerMu.RLock()
	defer packerMu.RUnlock()

	return chatInvitationPacker[pool]
}
