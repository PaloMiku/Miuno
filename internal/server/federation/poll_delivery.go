/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// DeliverVote delivers the vote of a question of another instance to the
// account that wrote the question.
//
// The upstream backend delivers the vote to the inbox of the account that
// wrote the question alone, because the vote names no other reader.
//
// Source: packages/backend/src/server/api/endpoints/notes/polls/vote.ts
func (s *Service) DeliverVote(ctx context.Context, voter *sqlc.User, voteID string, choice int,
	poll *sqlc.Poll, note *sqlc.Note, owner *sqlc.User) error {
	deliverer := s.deliverer
	if deliverer == nil {
		return nil
	}
	if voter == nil || poll == nil || note == nil || owner == nil {
		return fmt.Errorf("federation: the vote holds no account, question, note or account that wrote the question")
	}
	if note.URI == nil || *note.URI == "" {
		return fmt.Errorf("federation: the note of the question holds no address")
	}
	if owner.URI == nil || *owner.URI == "" {
		return fmt.Errorf("federation: the account that wrote the question holds no address")
	}
	if owner.Inbox == nil || *owner.Inbox == "" {
		return fmt.Errorf("federation: the account that wrote the question holds no inbox")
	}

	return deliverer.DeliverVote(ctx, voter.ID, voteID, choice, poll.Choices, *note.URI, *owner.URI, *owner.Inbox)
}

// DeliverQuestionUpdate delivers the change of the counts of a question of
// the instance to the followers of the account that wrote it.
//
// The upstream backend delivers the change after every vote, whatever
// instance the vote came from, and it delivers nothing when the question
// stays on this instance alone or when the account that wrote it lives on
// another instance: the counts of a question of another instance are handed
// over by that instance alone.
//
// Source: packages/backend/src/core/PollService.ts (deliverQuestionUpdate)
func (s *Service) DeliverQuestionUpdate(ctx context.Context, noteID string) error {
	deliverer := s.deliverer
	if deliverer == nil {
		return nil
	}

	queries := s.queries()
	if queries == nil {
		return fmt.Errorf("federation: the database of the instance is missing")
	}

	note, err := queries.NoteOfID(ctx, noteID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("federation: the note of the question is missing")
		}
		return fmt.Errorf("federation: look up the note of the question: %w", err)
	}

	// The upstream backend hands the change of a question that stays on this
	// instance alone to nobody.
	if note.LocalOnly {
		return nil
	}

	author, err := s.deps.Users.FindByID(ctx, note.UserID)
	if err != nil {
		return fmt.Errorf("federation: look up the account that wrote the question: %w", err)
	}
	if author == nil {
		return fmt.Errorf("federation: the account that wrote the question is missing")
	}
	if !author.IsLocal() {
		return nil
	}

	shape, err := s.noteOf(ctx, &note)
	if err != nil {
		return err
	}
	document, err := s.renderer.RenderNote(shape)
	if err != nil {
		return err
	}

	// The upstream backend wraps the change of a question into the context
	// of the federation, and it hands it to the followers of the account
	// that wrote the question and to the relay servers of the instance,
	// whatever the visibility of the question is.
	activity := s.renderer.AddContext(s.renderer.RenderUpdate(document, author.ID))

	if err := deliverer.DeliverToFollowers(ctx, author.ID, activity); err != nil {
		return err
	}
	return s.deliverToRelaysUnconditional(ctx, author.ID, activity)
}
