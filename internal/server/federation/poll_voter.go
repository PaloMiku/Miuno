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

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/poll"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// PollVoteService carries out the vote of an account of another instance with
// the service of the polls of the instance.
//
// The upstream backend writes the vote with the service `PollService` of it,
// which refuses the vote that the question does not accept, counts the vote
// in the question, publishes it on the stream of the note and delivers the
// activity of the vote to the account that wrote the question. The port asks
// the service of the polls of it for the same work, so that a vote of another
// instance and a vote of the instance take the same way and are counted the
// same way.
//
// Source: packages/backend/src/core/PollService.ts,
// packages/backend/src/core/activitypub/models/ApNoteService.ts
type PollVoteService struct {
	// Votes writes the votes of the polls of the instance.
	Votes *poll.Service

	// pool is the database of the instance.
	pool *db.Pool

	// accounts reads the accounts of the instance.
	accounts *user.Service
}

// Vote counts the vote of an account of another instance for a choice of a
// question of another instance.
//
// The upstream backend asks the service `PollService` for the vote, and it
// refuses the vote when the question holds it already or when the question is
// over, which the service of the polls of the port refuses as well.
func (s *PollVoteService) Vote(ctx context.Context, actor *activitypub.RemoteAccount, question *activitypub.RemotePoll, note activitypub.RemoteNote, choice int) error {
	if s == nil || s.Votes == nil {
		return fmt.Errorf("federation: the service of the polls is missing")
	}
	if actor == nil {
		return fmt.Errorf("federation: the account that voted is missing")
	}

	// The account that voted is in the database of the instance already,
	// because the instance carries the activity of the vote out in the name
	// of an account it knows.
	if s.accounts == nil {
		return fmt.Errorf("federation: the service of the accounts is missing")
	}
	me, err := s.accounts.FindByID(ctx, actor.ID)
	if err != nil {
		return fmt.Errorf("federation: look up the account that voted: %w", err)
	}
	if me == nil {
		return fmt.Errorf("federation: the account that voted is missing")
	}

	// The question of the vote is the note that the poll belongs to, and the
	// identifier of the poll is the identifier of the note of it. The note
	// that the service of the notes read out of the document of the vote
	// holds no identifier yet, because the identifier of a note is written
	// when the note is written into the database of the instance, and a vote
	// is counted before that.
	//
	// The upstream backend hands the note of the database of it to the
	// service of the polls of it, and the identifier of the poll is what the
	// port holds instead.
	if s.pool == nil {
		return fmt.Errorf("federation: the database of the instance is missing")
	}
	target, err := sqlc.New(s.pool).NoteOfID(ctx, question.NoteID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("federation: the note of the question is missing")
		}
		return fmt.Errorf("federation: look up the note of the question: %w", err)
	}

	return s.Votes.Vote(ctx, me, &target, choice)
}
