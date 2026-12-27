/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notification

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// NotifyOfEndedPoll tells the accounts of the instance that voted for the
// poll of a note, and the account that wrote the note, that the poll is
// over.
//
// The rules are the ones of the upstream EndedPollNotificationProcessorService:
// the account that wrote the note and every account that voted for the poll
// get a notification of the end of it, and the notification names the note
// of the poll. The account that lives on another instance gets nothing,
// because the telling of it belongs to the instance that holds it.
func (s *Service) NotifyOfEndedPoll(ctx context.Context, noteID string) error {
	if noteID == "" {
		return nil
	}

	// The upstream backend hands the telling to nobody when the note of the
	// question is gone or when the note holds no question any more.
	note, err := s.queries.NoteOfID(ctx, noteID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("notification: read the note of the question: %w", err)
	}
	if !note.HasPoll {
		return nil
	}

	recipients, err := s.queries.PollEndedRecipients(ctx, noteID)
	if err != nil {
		return fmt.Errorf("notification: read the accounts that voted for the poll: %w", err)
	}

	for _, userID := range recipients {
		if err := s.Create(ctx, userID, sqlc.Notification{
			Type:   "pollEnded",
			NoteID: noteID,
		}); err != nil {
			return err
		}
	}

	return nil
}

// noteByID reads a note, or answers nil when it is gone.
func (s *Service) noteByID(ctx context.Context, id string) (*sqlc.Note, error) {
	note, err := s.queries.NoteOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("notification: read the note: %w", err)
	}
	return &note, nil
}
