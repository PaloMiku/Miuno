/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package userreaction lists the reactions an account gave to the notes.
//
// The upstream implementation lives in the users/reactions endpoint
// (packages/backend/src/server/api/endpoints/users/reactions.ts). This port
// brings the rules of that endpoint over, minus the parts that only exist for
// federation.
package userreaction

import (
	"context"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// Result is a reaction an account gave to a note.
type Result struct {
	// Reaction is the reaction itself.
	Reaction sqlc.NoteReaction
	// Note is the note the reaction was given to.
	Note *sqlc.Note
}

// ListOptions describes a request for the reactions of an account.
type ListOptions struct {
	// Limit is the number of reactions the list holds.
	Limit int
	// SinceID is the identifier of the newest reaction of the list.
	SinceID *string
	// UntilID is the identifier of the oldest reaction of the list.
	UntilID *string
	// SinceDate is the moment of the newest reaction of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest reaction of the list.
	UntilDate *time.Time
}

// Service lists the reactions of the accounts.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{pool: pool, queries: queries, cfg: cfg}
}

// List returns the reactions an account gave to the notes.
//
// The rules are the ones of the upstream users/reactions endpoint: the notes
// the caller may not see are left out, and the notes that belong to an account
// that blocked the caller or that the caller muted are left out as well.
//
// The pagination is the one of the upstream QueryService.makePaginationQuery.
func (s *Service) List(ctx context.Context, targetID string, me *sqlc.User, opts ListOptions) ([]Result, error) {
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	params := sqlc.NoteReactionListParams{
		UserID:  targetID,
		SinceID: bounds.SinceID,
		UntilID: bounds.UntilID,
		Limit:   int32(opts.Limit),
	}
	if me != nil {
		params.MeID = &me.ID
	} else {
		// The setting of the instance that says what a visitor sees holds
		// only for a visitor.
		instance, err := meta.Load(ctx, s.pool)
		if err != nil {
			return nil, err
		}
		visitor := instance.UGCVisibilityForVisitor
		params.VisitorUgc = &visitor
	}

	var (
		reactions []sqlc.NoteReaction
		err       error
	)
	if bounds.Ascending {
		asc := sqlc.NoteReactionListAscParams(params)
		reactions, err = s.queries.NoteReactionListAsc(ctx, asc)
	} else {
		reactions, err = s.queries.NoteReactionList(ctx, params)
	}
	if err != nil {
		return nil, fmt.Errorf("userreaction: read the reactions: %w", err)
	}

	noteIDs := []string{}
	seen := map[string]struct{}{}
	for _, reaction := range reactions {
		if _, ok := seen[reaction.NoteID]; !ok {
			seen[reaction.NoteID] = struct{}{}
			noteIDs = append(noteIDs, reaction.NoteID)
		}
	}

	if len(reactions) == 0 {
		return []Result{}, nil
	}

	notes, err := s.notesByIDs(ctx, noteIDs)
	if err != nil {
		return nil, err
	}
	out := make([]Result, 0, len(reactions))
	for _, reaction := range reactions {
		found, ok := notes[reaction.NoteID]
		if !ok {
			continue
		}
		out = append(out, Result{Reaction: reaction, Note: found})
	}

	return out, nil
}

// Blockers returns the accounts that blocked the caller.
//
// The rules are the ones of the upstream CacheService.userBlockedCache.
func (s *Service) Blockers(ctx context.Context, meID string) (map[string]struct{}, error) {
	return ids(s.queries.BlockingBlockerIDs(ctx, meID))
}

// Mutees returns the accounts the caller muted.
//
// The rules are the ones of the upstream CacheService.userMutingsCache.
func (s *Service) Mutees(ctx context.Context, meID string) (map[string]struct{}, error) {
	return ids(s.queries.MutingMuteeIDs(ctx, meID))
}

// notesByIDs reads the notes with the given identifiers.
func (s *Service) notesByIDs(ctx context.Context, ids []string) (map[string]*sqlc.Note, error) {
	if len(ids) == 0 {
		return map[string]*sqlc.Note{}, nil
	}

	found, err := note.NewService(s.pool, s.queries, s.cfg).FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	out := make(map[string]*sqlc.Note, len(found))
	for _, item := range found {
		out[item.ID] = item
	}
	return out, nil
}

// ids reads the identifiers into a set.
func ids(rows []string, err error) (map[string]struct{}, error) {
	if err != nil {
		return nil, fmt.Errorf("userreaction: read the relations: %w", err)
	}

	out := make(map[string]struct{}, len(rows))
	for _, id := range rows {
		out[id] = struct{}{}
	}
	return out, nil
}
