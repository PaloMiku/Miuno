/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The reasons a pin can fail.
//
// The endpoint turns them into the errors the upstream backend answers with,
// which carry the identifiers a client matches on.
var (
	// ErrNoSuchNote is returned when the note does not belong to the account.
	ErrNoSuchNote = errors.New("user: no such note")
	// ErrPinLimitExceeded is returned when the account pinned too many notes.
	ErrPinLimitExceeded = errors.New("user: the pin limit is exceeded")
	// ErrAlreadyPinned is returned when the note is already pinned.
	ErrAlreadyPinned = errors.New("user: the note is already pinned")
)

// Pin pins a note of the account.
//
// The rules are the ones of the upstream NotePiningService.addPinned, which
// tells the followers of the account about the pin when the note is a public
// note of this instance.
//
// Source: packages/backend/src/core/NotePiningService.ts
func (s *Service) Pin(ctx context.Context, me *sqlc.User, noteID string) error {
	note, err := s.noteOf(ctx, me.ID, noteID)
	if err != nil {
		return err
	}
	if note == nil {
		return ErrNoSuchNote
	}

	policies, err := s.Policies(ctx, me.ID)
	if err != nil {
		return err
	}

	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		count, err := q.UserPinCount(ctx, me.ID)
		if err != nil {
			return fmt.Errorf("user: count the pinned notes: %w", err)
		}
		if count >= policyInt(policies, "pinLimit") {
			return ErrPinLimitExceeded
		}

		pinned, err := q.UserPinExists(ctx, sqlc.UserPinExistsParams{
			UserID: me.ID,
			NoteID: noteID,
		})
		if err != nil {
			return fmt.Errorf("user: look up the pinned note: %w", err)
		}
		if pinned {
			return ErrAlreadyPinned
		}

		if err := q.UserPinCreate(ctx, sqlc.UserPinCreateParams{
			ID:     mid.AID(time.Now()),
			UserID: me.ID,
			NoteID: noteID,
		}); err != nil {
			return fmt.Errorf("user: pin the note: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}

	s.deliverPinnedChange(ctx, me, note, true)

	return nil
}

// Unpin takes the pin of a note of the account back.
//
// The rules are the ones of the upstream NotePiningService.removePinned.
//
// Source: packages/backend/src/core/NotePiningService.ts
func (s *Service) Unpin(ctx context.Context, me *sqlc.User, noteID string) error {
	note, err := s.noteOf(ctx, me.ID, noteID)
	if err != nil {
		return err
	}
	if note == nil {
		return ErrNoSuchNote
	}

	if err := s.queries.UserPinDelete(ctx, sqlc.UserPinDeleteParams{
		UserID: me.ID,
		NoteID: noteID,
	}); err != nil {
		return fmt.Errorf("user: unpin the note: %w", err)
	}

	s.deliverPinnedChange(ctx, me, note, false)

	return nil
}

// PinnedNoteIDs answers the notes of the given identifiers that the account
// pinned.
//
// The set of the pins of an account is read once for a page of statuses
// rather than once for each status of it, because a status asks a question
// the page already answered.
func (s *Service) PinnedNoteIDs(ctx context.Context, userID string, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	if userID == "" || len(ids) == 0 {
		return out, nil
	}

	noteIDs, err := s.queries.UserPinnedNoteIDsOfIDs(ctx, sqlc.UserPinnedNoteIDsOfIDsParams{
		UserID:  userID,
		NoteIDs: ids,
	})
	if err != nil {
		return nil, fmt.Errorf("user: read the pins of the account: %w", err)
	}
	for _, id := range noteIDs {
		out[id] = true
	}

	return out, nil
}

// deliverPinnedChange tells the followers of the account that a note of it was
// pinned, or taken out of the featured notes of it.
//
// The upstream backend tells them only when the account lives on this instance
// and the note is a public note that did not stay on the instance: a note that
// only this instance holds is of no account to the followers of another
// instance, and the pinning of a note of an account of another instance is
// told by the instance of that account.
//
// A delivery that fails may not fail the call: the pin is written already, and
// a client cannot tell a pin that was written from one that was not.
//
// Source: packages/backend/src/core/NotePiningService.ts:80
func (s *Service) deliverPinnedChange(ctx context.Context, me *sqlc.User, note *sqlc.Note, added bool) {
	deliverer := s.currentDeliverer()
	if deliverer == nil || me == nil || note == nil || !me.IsLocal() || note.LocalOnly {
		return
	}
	if note.Visibility != "public" && note.Visibility != "home" {
		return
	}

	if err := deliverer.DeliverPinnedChange(ctx, me, note, added); err != nil {
		slog.Default().Warn("the change of the featured notes was not told to the followers",
			"user", me.ID, "note", note.ID, "error", err)
	}
}

// noteOf returns the note of the account, and nothing when the account holds
// no such note.
//
// The upstream backend looks the note up by its identifier and the identifier
// of the account together, so that an account pins none but the notes of its
// own.
//
// Source: packages/backend/src/core/NotePiningService.ts
func (s *Service) noteOf(ctx context.Context, userID, noteID string) (*sqlc.Note, error) {
	note, err := s.queries.NoteOfIDAndUser(ctx, sqlc.NoteOfIDAndUserParams{
		ID:     noteID,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("user: look up the note: %w", err)
	}

	return &note, nil
}
