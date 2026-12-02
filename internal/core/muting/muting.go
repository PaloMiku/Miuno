/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package muting holds the accounts that one account does not want to see
// the notes of.
//
// The upstream implementation lives in the UserMutingService and in the
// UserRenoteMutingService (packages/backend/src/core).
package muting

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// Service keeps the mutes of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{pool: pool, queries: queries, cfg: cfg}
}

// Mute mutes the target for the account.
//
// The rules are the ones of the upstream UserMutingService.mute.
func (s *Service) Mute(ctx context.Context, account, target *sqlc.User, expiresAt *time.Time) error {
	if err := s.queries.MutingCreate(ctx, sqlc.MutingCreateParams{
		ID:        mid.AID(time.Now()),
		MuterID:   account.ID,
		MuteeID:   target.ID,
		ExpiresAt: momentAt(expiresAt),
	}); err != nil {
		return fmt.Errorf("muting: write the mute: %w", err)
	}
	return nil
}

// Unmute takes the mute of the target back.
//
// The rules are the ones of the upstream UserMutingService.unmute.
func (s *Service) Unmute(ctx context.Context, muterID, muteeID string) error {
	if err := s.queries.MutingDelete(ctx, sqlc.MutingDeleteParams{
		MuterID: muterID,
		MuteeID: muteeID,
	}); err != nil {
		return fmt.Errorf("muting: delete the mute: %w", err)
	}
	return nil
}

// Exists reports whether the account mutes the target.
func (s *Service) Exists(ctx context.Context, muterID, muteeID string) (bool, error) {
	exists, err := s.queries.MutingExistsBetween(ctx, sqlc.MutingExistsBetweenParams{
		MuterID: muterID,
		MuteeID: muteeID,
	})
	if err != nil {
		return false, fmt.Errorf("muting: look up the mute: %w", err)
	}
	return exists, nil
}

// Find returns the mute of the target, or nil when there is none.
func (s *Service) Find(ctx context.Context, muterID, muteeID string) (*sqlc.Muting, error) {
	muting, err := s.queries.MutingOf(ctx, sqlc.MutingOfParams{
		MuterID: muterID,
		MuteeID: muteeID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("muting: look up the mute: %w", err)
	}
	return &muting, nil
}

// ListOptions describes a request for a list of mutes.
type ListOptions struct {
	// MuterID is the identifier of the account that mutes.
	MuterID string
	// SinceID is the identifier of the newest mute of the list.
	SinceID *string
	// UntilID is the identifier of the oldest mute of the list.
	UntilID *string
	// SinceDate is the moment of the newest mute of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest mute of the list.
	UntilDate *time.Time
	// Limit is the number of mutes the list holds.
	Limit int
}

// List returns the mutes of the account.
//
// The pagination is the one of the upstream QueryService.makePaginationQuery.
func (s *Service) List(ctx context.Context, opts ListOptions) ([]sqlc.Muting, error) {
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	params := sqlc.MutingListParams{
		MuterID: opts.MuterID,
		SinceID: bounds.SinceID,
		UntilID: bounds.UntilID,
		Limit:   int32(opts.Limit),
	}

	// The list is ordered by the identifier of the mute, from the newest to
	// the oldest, or the other way round when the caller asks for the mutes
	// since a moment or an identifier.
	if bounds.Ascending {
		return s.queries.MutingListAsc(ctx, sqlc.MutingListAscParams(params))
	}
	return s.queries.MutingList(ctx, params)
}

// Pack renders a mute.
//
// The rules are the ones of the upstream MutingEntityService.pack.
func (s *Service) Pack(ctx context.Context, muting sqlc.Muting, me *sqlc.User) (map[string]any, error) {
	createdAt, err := mid.ParseAID(muting.ID)
	if err != nil {
		return nil, fmt.Errorf("muting: read the creation time: %w", err)
	}

	mutee, err := user.NewService(s.pool, s.queries, s.cfg).FindByID(ctx, muting.MuteeID)
	if err != nil {
		return nil, err
	}
	if mutee == nil {
		return nil, fmt.Errorf("muting: the muted account %s is gone", muting.MuteeID)
	}

	packed, err := user.NewService(s.pool, s.queries, s.cfg).Pack(ctx, mutee, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}

	var expiresAt any
	if sqlc.HasMoment(muting.ExpiresAt) {
		expiresAt = sqlc.Moment(muting.ExpiresAt).UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
	}

	return map[string]any{
		"id":        muting.ID,
		"createdAt": createdAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		"expiresAt": expiresAt,
		"muteeId":   muting.MuteeID,
		"mutee":     packed,
	}, nil
}

// PackMany renders a list of mutes in one batch.
//
// The muted accounts are read and packed for the whole list rather than once
// per mute, so a page costs one round of queries.
func (s *Service) PackMany(ctx context.Context, mutings []sqlc.Muting, me *sqlc.User) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(mutings))
	if len(mutings) == 0 {
		return out, nil
	}

	ids := make([]string, 0, len(mutings))
	for _, muting := range mutings {
		ids = append(ids, muting.MuteeID)
	}

	users := user.NewService(s.pool, s.queries, s.cfg)
	found, err := users.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	packed, err := users.PackMany(ctx, found, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}
	byID := make(map[string]map[string]any, len(found))
	for i := range found {
		byID[found[i].ID] = packed[i]
	}

	for _, muting := range mutings {
		createdAt, err := mid.ParseAID(muting.ID)
		if err != nil {
			return nil, fmt.Errorf("muting: read the creation time: %w", err)
		}

		mutee, ok := byID[muting.MuteeID]
		if !ok {
			return nil, fmt.Errorf("muting: the muted account %s is gone", muting.MuteeID)
		}

		var expiresAt any
		if sqlc.HasMoment(muting.ExpiresAt) {
			expiresAt = sqlc.Moment(muting.ExpiresAt).UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
		}

		out = append(out, map[string]any{
			"id":        muting.ID,
			"createdAt": createdAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
			"expiresAt": expiresAt,
			"muteeId":   muting.MuteeID,
			"mutee":     mutee,
		})
	}

	return out, nil
}

// RenoteMute mutes the renotes of the target for the account.
//
// The rules are the ones of the upstream UserRenoteMutingService.mute.
func (s *Service) RenoteMute(ctx context.Context, account, target *sqlc.User) error {
	if err := s.queries.RenoteMutingCreate(ctx, sqlc.RenoteMutingCreateParams{
		ID:      mid.AID(time.Now()),
		MuterID: account.ID,
		MuteeID: target.ID,
	}); err != nil {
		return fmt.Errorf("muting: write the mute of the renotes: %w", err)
	}
	return nil
}

// RenoteUnmute takes the mute of the renotes of the target back.
//
// The rules are the ones of the upstream UserRenoteMutingService.unmute.
func (s *Service) RenoteUnmute(ctx context.Context, muterID, muteeID string) error {
	if err := s.queries.RenoteMutingDelete(ctx, sqlc.RenoteMutingDeleteParams{
		MuterID: muterID,
		MuteeID: muteeID,
	}); err != nil {
		return fmt.Errorf("muting: delete the mute of the renotes: %w", err)
	}
	return nil
}

// RenoteExists reports whether the account mutes the renotes of the target.
func (s *Service) RenoteExists(ctx context.Context, muterID, muteeID string) (bool, error) {
	exists, err := s.queries.RenoteMutingExists(ctx, sqlc.RenoteMutingExistsParams{
		MuterID: muterID,
		MuteeID: muteeID,
	})
	if err != nil {
		return false, fmt.Errorf("muting: look up the mute of the renotes: %w", err)
	}
	return exists, nil
}

// RenoteFind returns the mute of the renotes of the target, or nil when
// there is none.
func (s *Service) RenoteFind(ctx context.Context, muterID, muteeID string) (*sqlc.RenoteMuting, error) {
	muting, err := s.queries.RenoteMutingOf(ctx, sqlc.RenoteMutingOfParams{
		MuterID: muterID,
		MuteeID: muteeID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("muting: look up the mute of the renotes: %w", err)
	}
	return &muting, nil
}

// RenoteList returns the mutes of the renotes of the account.
//
// The pagination is the one of the upstream QueryService.makePaginationQuery.
func (s *Service) RenoteList(ctx context.Context, opts ListOptions) ([]sqlc.RenoteMuting, error) {
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	params := sqlc.RenoteMutingListParams{
		MuterID: opts.MuterID,
		SinceID: bounds.SinceID,
		UntilID: bounds.UntilID,
		Limit:   int32(opts.Limit),
	}

	// The list is ordered by the identifier of the mute, from the newest to
	// the oldest, or the other way round when the caller asks for the mutes
	// since a moment or an identifier.
	if bounds.Ascending {
		return s.queries.RenoteMutingListAsc(ctx, sqlc.RenoteMutingListAscParams(params))
	}
	return s.queries.RenoteMutingList(ctx, params)
}

// RenotePack renders a mute of the renotes.
//
// The rules are the ones of the upstream RenoteMutingEntityService.pack.
func (s *Service) RenotePack(ctx context.Context, muting sqlc.RenoteMuting, me *sqlc.User) (map[string]any, error) {
	createdAt, err := mid.ParseAID(muting.ID)
	if err != nil {
		return nil, fmt.Errorf("muting: read the creation time: %w", err)
	}

	mutee, err := user.NewService(s.pool, s.queries, s.cfg).FindByID(ctx, muting.MuteeID)
	if err != nil {
		return nil, err
	}
	if mutee == nil {
		return nil, fmt.Errorf("muting: the muted account %s is gone", muting.MuteeID)
	}

	packed, err := user.NewService(s.pool, s.queries, s.cfg).Pack(ctx, mutee, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"id":        muting.ID,
		"createdAt": createdAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		"muteeId":   muting.MuteeID,
		"mutee":     packed,
	}, nil
}

// momentAt returns the moment a caller names, and nothing when the caller
// names none.
//
// The rows of the tree hold their moments in the type of the driver, and a
// column that holds no moment is a column that holds nothing.
func momentAt(moment *time.Time) pgtype.Timestamptz {
	if moment == nil {
		return pgtype.Timestamptz{}
	}
	return sqlc.At(*moment)
}
