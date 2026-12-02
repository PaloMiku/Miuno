/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package poll keeps the polls of the notes.
//
// The upstream implementation lives in the PollService and in the endpoints
// of the polls (packages/backend/src/server/api/endpoints/notes/polls). This
// port brings the rules of both over, minus the parts that only exist for
// federation.
package poll

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The reasons a vote cannot be given.
//
// The names are the codes the upstream backend answers with.
var (
	// ErrNoPoll is returned when the note does not attach a poll.
	ErrNoPoll = errors.New("NO_POLL")
	// ErrInvalidChoice is returned when the choice is not one of the poll.
	ErrInvalidChoice = errors.New("INVALID_CHOICE")
	// ErrAlreadyVoted is returned when the account already voted.
	ErrAlreadyVoted = errors.New("ALREADY_VOTED")
	// ErrAlreadyExpired is returned when the poll is over.
	ErrAlreadyExpired = errors.New("ALREADY_EXPIRED")
	// ErrYouHaveBeenBlocked is returned when the author of the note blocked
	// the account.
	ErrYouHaveBeenBlocked = errors.New("YOU_HAVE_BEEN_BLOCKED")
)

// Service keeps the polls of the instance.
type Service struct {
	pool    *db.Pool
	queries *sqlc.Queries
	cfg     *config.Config
	notes   note.Reader
	users   *user.Service

	// Deliver delivers an activity to the account of another instance.
	//
	// The upstream backend delivers the vote of a question of another
	// instance to the account that wrote the question, and it delivers the
	// change of the question to the followers of the account that wrote it.
	//
	// A nil value means that the port delivers nothing.
	//
	// Source: packages/backend/src/server/api/endpoints/notes/polls/vote.ts,
	// packages/backend/src/core/PollService.ts
	Deliver Deliverer
}

// Deliverer delivers the activities of the polls of the instance.
type Deliverer interface {
	// DeliverVote delivers the vote of a question of another instance.
	DeliverVote(ctx context.Context, voter *sqlc.User, voteID string, choice int,
		poll *sqlc.Poll, note *sqlc.Note, owner *sqlc.User) error

	// DeliverQuestionUpdate delivers the change of the counts of a question
	// of the instance to the followers of the account that wrote it.
	//
	// The upstream backend delivers the change after every vote, whatever
	// instance the vote came from, and it delivers nothing when the account
	// that wrote the question lives on another instance or when the
	// question stays on this instance alone.
	//
	// Source: packages/backend/src/core/PollService.ts (deliverQuestionUpdate)
	DeliverQuestionUpdate(ctx context.Context, noteID string) error
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, notes note.Reader, opts ...func(*Service)) *Service {
	s := &Service{
		pool:    pool,
		queries: queries,
		cfg:     cfg,
		notes:   notes,
		users:   user.NewService(pool, queries, cfg),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// WithDeliverer hands the service the deliverer of the federation.
func WithDeliverer(d Deliverer) func(*Service) {
	return func(s *Service) {
		s.Deliver = d
	}
}

// Vote makes the vote of an account for a choice of a poll.
//
// The rules are the ones of the upstream notes/polls/vote endpoint.
func (s *Service) Vote(ctx context.Context, me *sqlc.User, n *sqlc.Note, choice int) error {
	if !n.HasPoll {
		return ErrNoPoll
	}

	// The author of the note may have blocked the account.
	if n.UserID != me.ID {
		blocked, err := s.notes.Blocked(ctx, n.UserID, me.ID)
		if err != nil {
			return err
		}
		if blocked {
			return ErrYouHaveBeenBlocked
		}
	}

	p, err := s.find(ctx, n.ID)
	if err != nil {
		return err
	}
	if p == nil {
		return ErrNoPoll
	}

	if sqlc.HasMoment(p.ExpiresAt) && sqlc.Moment(p.ExpiresAt).Before(time.Now()) {
		return ErrAlreadyExpired
	}

	if choice < 0 || choice >= len(p.Choices) {
		return ErrInvalidChoice
	}

	voted, err := s.votes(ctx, n.ID, me.ID)
	if err != nil {
		return err
	}
	if len(voted) > 0 {
		if p.Multiple {
			for _, c := range voted {
				if c == choice {
					return ErrAlreadyVoted
				}
			}
		} else {
			return ErrAlreadyVoted
		}
	}

	voteID := mid.AID(time.Now())

	// The vote and its count have to become visible together. The SQL query
	// translates the caller's zero-based choice to the database array index.
	if err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if err := q.PollVoteCreate(ctx, sqlc.PollVoteCreateParams{
			ID:     voteID,
			UserID: me.ID,
			NoteID: n.ID,
			Choice: int32(choice),
		}); err != nil {
			return fmt.Errorf("poll: write the vote: %w", err)
		}

		// The database count is updated atomically, so simultaneous votes do
		// not overwrite one another.
		if err := q.PollVoteCount(ctx, sqlc.PollVoteCountParams{
			Choice: int32(choice),
			NoteID: n.ID,
		}); err != nil {
			return fmt.Errorf("poll: raise the count of the choice: %w", err)
		}
		return nil
	}); err != nil {
		return err
	}

	s.publish(n, "pollVoted", map[string]any{
		"choice": choice,
		"userId": me.ID,
	})

	// The vote and the count of it are written down already, so the work
	// that follows hands nothing back to the caller: a caller that is told
	// of a failure would give the vote again, and the vote would be refused
	// as one that was counted already.
	//
	// The upstream backend delivers the vote to the account of another
	// instance that wrote the question, and it does so only for a vote that
	// an account of this instance carried out: a vote that an account of
	// another instance carries out reaches the instance that wrote the
	// question from the account alone, and the port counts the vote and
	// keeps no note of it.
	//
	// Source: packages/backend/src/server/api/endpoints/notes/polls/vote.ts
	if s.Deliver != nil {
		if me.IsLocal() && n.UserHost != nil {
			owner, err := s.users.FindByID(ctx, n.UserID)
			if err != nil {
				slog.Default().Warn("poll: read the account that wrote the question", "error", err)
			} else if owner == nil {
				slog.Default().Warn("poll: the account that wrote the question is missing")
			} else if err := s.Deliver.DeliverVote(ctx, me, voteID, choice, p, n, owner); err != nil {
				slog.Default().Warn("poll: deliver the vote", "error", err)
			}
		}

		// The upstream backend tells the followers of the account that wrote
		// the question of the change of the counts of it after every vote,
		// whatever instance the vote came from.
		//
		// Source: packages/backend/src/core/PollService.ts (deliverQuestionUpdate)
		if err := s.Deliver.DeliverQuestionUpdate(ctx, n.ID); err != nil {
			slog.Default().Warn("poll: deliver the change of the question", "error", err)
		}
	}

	return nil
}

// RecommendationOptions describes a request for a list of recommended polls.
type RecommendationOptions struct {
	// Limit is the number of notes the list holds.
	Limit int
	// Offset is the number of notes the list leaves out.
	Offset int
	// ExcludeChannels leaves the notes of the channels out.
	ExcludeChannels bool
}

// Recommendation returns the notes that hold a poll the account may vote for.
//
// The rules are the ones of the upstream notes/polls/recommendation endpoint.
// The polls that are over, the polls the account already voted for and the
// polls of the accounts it muted are left out.
//
// The upstream backend only recommends the polls of the accounts of its own
// instance. This port has no account of another instance, so the rule holds
// for every poll.
func (s *Service) Recommendation(ctx context.Context, me *sqlc.User, opts RecommendationOptions) ([]*sqlc.Note, error) {
	noteIDs, err := s.queries.PollRecommendation(ctx, sqlc.PollRecommendationParams{
		UserID:          me.ID,
		ExcludeChannels: opts.ExcludeChannels,
		Limit:           int32(opts.Limit),
		Offset:          int32(opts.Offset),
	})
	if err != nil {
		return nil, fmt.Errorf("poll: read the polls: %w", err)
	}

	if len(noteIDs) == 0 {
		return nil, nil
	}

	// The notes come from the newest to the oldest.
	notes, err := s.queries.NoteOfIDs(ctx, noteIDs)
	if err != nil {
		return nil, fmt.Errorf("poll: read the notes: %w", err)
	}

	out := make([]*sqlc.Note, 0, len(notes))
	for i := range notes {
		out = append(out, &notes[i])
	}

	return out, nil
}

// Pack renders the notes of a list of recommended polls.
func (s *Service) Pack(ctx context.Context, notes []*sqlc.Note, me *sqlc.User) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(notes))
	for _, n := range notes {
		packed, err := s.notes.Pack(ctx, n, me, note.PackOptions{Detail: true})
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// find returns the poll of a note, or nil when there is none.
func (s *Service) find(ctx context.Context, noteID string) (*sqlc.Poll, error) {
	poll, err := s.queries.PollOfNote(ctx, noteID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("poll: read the poll: %w", err)
	}
	return &poll, nil
}

// votes returns the choices an account voted for.
func (s *Service) votes(ctx context.Context, noteID, userID string) ([]int, error) {
	choices, err := s.queries.PollVoteChoices(ctx, sqlc.PollVoteChoicesParams{
		NoteID: noteID,
		UserID: userID,
	})
	if err != nil {
		return nil, fmt.Errorf("poll: read the votes: %w", err)
	}

	out := make([]int, 0, len(choices))
	for _, choice := range choices {
		out = append(out, int(choice))
	}
	return out, nil
}

// publish announces a change of a note.
//
// The upstream backend publishes the change on the channel of the note, which
// the connections that watch the note listen to.
func (s *Service) publish(n *sqlc.Note, kind string, body map[string]any) {
	stream.Default.Publish(stream.Event{
		Type: "noteStream",
		Body: stream.NoteStreamEvent{
			ID:             n.ID,
			UserID:         n.UserID,
			Visibility:     string(n.Visibility),
			VisibleUserIDs: n.VisibleUserIDs,
			Type:           kind,
			Body:           body,
		},
	})
}
