/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package reaction

import (
	"context"
	"log/slog"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// Deliverer tells the instances of the other networks of the reaction of an
// account of this one.
//
// The upstream backend renders the activities of the liking and of the taking
// of it back with the service `ApRendererService` and delivers them with the
// service `ApDeliverManagerService`. The port takes the deliverer from the
// outside, so that the package of the reactions does not have to know of the
// renderer nor of the queue of the delivery.
//
// Source: packages/backend/src/core/ReactionService.ts
type Deliverer interface {
	// DeliverLike tells the instances of the other networks that an account
	// of this one reacted to a note.
	//
	// The rules are the ones of the upstream ReactionService.create: the
	// liking goes to the account that wrote the note when that account
	// lives on another instance, and to the followers of the account that
	// reacts when the note is public, for the home of the account, or for
	// its followers alone. A note that is only for the accounts it names
	// goes to those of them that live on other instances.
	//
	// Source: packages/backend/src/core/ReactionService.ts:267
	DeliverLike(ctx context.Context, reaction *sqlc.NoteReaction, note *sqlc.Note, me *sqlc.User) error

	// DeliverUndoLike tells the instances of the other networks that an
	// account of this one took its reaction back.
	//
	// The rules are the ones of the upstream ReactionService.delete: the
	// taking back goes to the account that wrote the note and to the
	// followers of the account that reacts, whatever the visibility of the
	// note is.
	//
	// Source: packages/backend/src/core/ReactionService.ts:328
	DeliverUndoLike(ctx context.Context, reaction *sqlc.NoteReaction, note *sqlc.Note, me *sqlc.User) error
}

// currentDeliverer returns the deliverer of the service.
//
// It answers with nothing when the service was built without one, and the
// delivery of the instance is off then.
func (s *Service) currentDeliverer() Deliverer {
	return s.deliverer
}

// deliver tells the instances of the other networks of a reaction.
//
// The upstream backend delivers only the reaction of an account of the
// instance, and only when the note does not stay on this instance. The
// reaction is written whatever the delivery makes of itself, so a failure of
// the delivery is a notice in the log rather than an answer to the caller,
// which would react a second time.
//
// Source: packages/backend/src/core/ReactionService.ts
func (s *Service) deliver(ctx context.Context, tell func(Deliverer) error, note *sqlc.Note, me *sqlc.User) {
	if note.LocalOnly {
		return
	}
	if me == nil || !me.IsLocal() {
		return
	}

	d := s.currentDeliverer()
	if d == nil {
		return
	}

	if err := tell(d); err != nil {
		slog.Default().Warn("the reaction was not told to the instances of the other networks", "noteId", note.ID, "error", err)
	}
}
