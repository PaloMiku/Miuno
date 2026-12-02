/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package favorite keeps the notes that the accounts marked as favorites.
//
// The upstream implementation lives in the endpoints of the notes
// (packages/backend/src/server/api/endpoints/notes/favorites). This port
// brings the rules of those endpoints over.
package favorite

import (
	"context"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// Service keeps the favorites of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{pool: pool, queries: queries, cfg: cfg}
}

// Create marks a note as a favorite of an account.
//
// The rules are the ones of the upstream notes/favorites/create endpoint.
func (s *Service) Create(ctx context.Context, userID, noteID string) error {
	err := s.queries.NoteFavoriteCreate(ctx, sqlc.NoteFavoriteCreateParams{
		ID:     mid.AID(time.Now()),
		UserID: userID,
		NoteID: noteID,
	})
	if err != nil {
		return fmt.Errorf("favorite: write the favorite: %w", err)
	}
	return nil
}

// Delete takes the favorite of a note away.
//
// The rules are the ones of the upstream notes/favorites/delete endpoint.
func (s *Service) Delete(ctx context.Context, userID, noteID string) error {
	err := s.queries.NoteFavoriteDelete(ctx, sqlc.NoteFavoriteDeleteParams{
		UserID: userID,
		NoteID: noteID,
	})
	if err != nil {
		return fmt.Errorf("favorite: delete the favorite: %w", err)
	}
	return nil
}

// Exists reports whether an account marked a note as a favorite.
//
// The rules are the ones of the upstream notes/favorites/create endpoint.
func (s *Service) Exists(ctx context.Context, userID, noteID string) (bool, error) {
	exists, err := s.queries.NoteFavoriteExists(ctx, sqlc.NoteFavoriteExistsParams{
		UserID: userID,
		NoteID: noteID,
	})
	if err != nil {
		return false, fmt.Errorf("favorite: look up the favorite: %w", err)
	}
	return exists, nil
}

// KeptNoteIDs answers the notes of the given identifiers that the account
// kept.
//
// The set of the notes an account kept is read once for a page of statuses
// rather than once for each status of it, because a status asks a question
// the page already answered.
func (s *Service) KeptNoteIDs(ctx context.Context, userID string, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	if userID == "" || len(ids) == 0 {
		return out, nil
	}

	notes, err := s.queries.NoteFavoriteNoteIDs(ctx, sqlc.NoteFavoriteNoteIDsParams{
		UserID:  userID,
		NoteIDs: ids,
	})
	if err != nil {
		return nil, fmt.Errorf("favorite: read the favorites of the account: %w", err)
	}
	for _, id := range notes {
		out[id] = true
	}

	return out, nil
}

// ListOptions describes a request for a list of favorites.
type ListOptions struct {
	// SinceID is the identifier of the newest favorite of the list.
	SinceID *string
	// UntilID is the identifier of the oldest favorite of the list.
	UntilID *string
	// SinceDate is the moment of the newest favorite of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest favorite of the list.
	UntilDate *time.Time
	// Limit is the number of favorites the list holds.
	Limit int
}

// List returns the favorites of an account.
//
// The pagination is the one of the upstream QueryService.makePaginationQuery.
func (s *Service) List(ctx context.Context, userID string, opts ListOptions) ([]sqlc.NoteFavorite, error) {
	// The ends of the list are resolved by the shared rule of the
	// pagination, because a client that names an identifier and a moment
	// gets the list the identifier describes, which is the list the upstream
	// backend gives it.
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	params := sqlc.NoteFavoriteListParams{
		UserID:  userID,
		SinceID: bounds.SinceID,
		UntilID: bounds.UntilID,
		Limit:   int32(opts.Limit),
	}

	// The order of the list is the order of the pagination: a list that names
	// the newest row of it walks down the list, and a list that names the
	// oldest one walks up.
	var (
		favorites []sqlc.NoteFavorite
		err       error
	)
	if bounds.Ascending {
		asc := sqlc.NoteFavoriteListAscParams(params)
		favorites, err = s.queries.NoteFavoriteListAsc(ctx, asc)
	} else {
		favorites, err = s.queries.NoteFavoriteList(ctx, params)
	}
	if err != nil {
		return nil, fmt.Errorf("favorite: read the favorites: %w", err)
	}
	return favorites, nil
}

// Pack renders a favorite.
//
// The rules are the ones of the upstream NoteFavoriteEntityService.
func (s *Service) Pack(ctx context.Context, favorite sqlc.NoteFavorite, me *sqlc.User) (map[string]any, error) {
	packed, err := s.PackMany(ctx, []sqlc.NoteFavorite{favorite}, me)
	if err != nil {
		return nil, err
	}
	return packed[0], nil
}

// PackMany renders a list of favorites in one batch.
//
// The notes of the favorites are read and packed for the whole list rather
// than once per favorite, so a page costs one round of queries.
func (s *Service) PackMany(ctx context.Context, favorites []sqlc.NoteFavorite, me *sqlc.User) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(favorites))
	if len(favorites) == 0 {
		return out, nil
	}

	ids := make([]string, 0, len(favorites))
	for _, favorite := range favorites {
		ids = append(ids, favorite.NoteID)
	}

	packedNotes, err := note.NewService(s.pool, s.queries, s.cfg).PackNotes(ctx, ids, me)
	if err != nil {
		return nil, err
	}

	for _, favorite := range favorites {
		createdAt, err := mid.ParseAID(favorite.ID)
		if err != nil {
			return nil, fmt.Errorf("favorite: read the creation time: %w", err)
		}

		packed, ok := packedNotes[favorite.NoteID]
		if !ok {
			return nil, fmt.Errorf("favorite: the note %s is gone", favorite.NoteID)
		}

		out = append(out, map[string]any{
			"id":        favorite.ID,
			"createdAt": createdAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
			"noteId":    favorite.NoteID,
			"note":      packed,
		})
	}

	return out, nil
}
