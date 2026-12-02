/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package ad reads and writes the advertisements of the instance.
//
// The rules are the ones of the upstream admin/ad endpoints
// (packages/backend/src/server/api/endpoints/admin/ad).
package ad

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/jackc/pgx/v5/pgtype"
)

// adUpdatableColumns lists the columns that a change of an advertisement may
// write.
//
// The list keeps the names of the columns away from the callers, so that a
// caller may not write a column of its own choosing.
var adUpdatableColumns = []string{
	"url",
	"place",
	"priority",
	"ratio",
	"memo",
	"imageUrl",
	"expiresAt",
	"startsAt",
	"dayOfWeek",
	"isSensitive",
}

// Service reads and writes the advertisements of the instance.
type Service struct {
	pool    *db.Pool
	queries *sqlc.Queries
}

// New returns a service that works on the given pool and the queries the
// compiler wrote.
func New(pool *db.Pool, queries *sqlc.Queries) *Service {
	return &Service{pool: pool, queries: queries}
}

// CreateOptions describes an advertisement to make.
type CreateOptions struct {
	// URL is the address the advertisement leads to.
	URL string
	// Memo describes the advertisement.
	Memo string
	// Place tells where the advertisement is shown.
	Place string
	// Priority orders the advertisements.
	Priority string
	// Ratio is the share of the advertisements that the advertisement takes.
	Ratio int
	// ExpiresAt is the moment the advertisement stops being shown.
	ExpiresAt time.Time
	// StartsAt is the moment the advertisement starts being shown.
	StartsAt time.Time
	// ImageURL is the address of the picture of the advertisement.
	ImageURL string
	// DayOfWeek tells the day of the week the advertisement is shown on.
	DayOfWeek int
	// IsSensitive reports whether the advertisement is only shown to the
	// accounts that want to see the sensitive ones.
	IsSensitive bool
}

// Create makes an advertisement.
func (s *Service) Create(ctx context.Context, opts CreateOptions) (*sqlc.Ad, error) {
	now := time.Now()
	id := mid.AID(now)

	if err := s.queries.AdCreate(ctx, sqlc.AdCreateParams{
		ID:          id,
		ExpiresAt:   sqlc.At(opts.ExpiresAt),
		StartsAt:    sqlc.At(opts.StartsAt),
		Place:       opts.Place,
		Priority:    opts.Priority,
		Ratio:       int32(opts.Ratio),
		URL:         opts.URL,
		ImageURL:    opts.ImageURL,
		Memo:        opts.Memo,
		DayOfWeek:   int32(opts.DayOfWeek),
		IsSensitive: opts.IsSensitive,
	}); err != nil {
		return nil, fmt.Errorf("ad: insert the advertisement: %w", err)
	}

	return s.FindByID(ctx, id)
}

// FindByID returns the advertisement with the given identifier.
//
// It returns nil when there is no such advertisement.
func (s *Service) FindByID(ctx context.Context, id string) (*sqlc.Ad, error) {
	found, err := s.queries.AdOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ad: look up the advertisement: %w", err)
	}
	return &found, nil
}

// ListOptions describes a request for a list of advertisements.
type ListOptions struct {
	// Publishing keeps only the advertisements that are shown, or only the ones
	// that are not.
	//
	// A nil value asks for every advertisement.
	Publishing *bool
	// SinceID is the identifier of the newest advertisement of the list.
	SinceID *string
	// UntilID is the identifier of the oldest advertisement of the list.
	UntilID *string
	// SinceDate is the moment of the newest advertisement of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest advertisement of the list.
	UntilDate *time.Time
	// Limit is the number of advertisements the list holds.
	Limit int
}

// List returns the advertisements that match the given options.
//
// The rules are the ones of the upstream admin/ad/list endpoint.
//
// The condition of the publishing holds an OR that the upstream backend does
// not group, so that the advertisements that start later than now are in the
// list of the advertisements that are not shown, even when the pagination
// leaves them out. The port keeps the shape of it.
func (s *Service) List(ctx context.Context, opts ListOptions) ([]sqlc.Ad, error) {
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})
	now := pgtype.Timestamptz{Time: time.Now(), Valid: true}
	limit := int32(opts.Limit)

	// The order of the list is the order of the pagination: a list that names
	// the newest row walks down, and one that names the oldest row walks up.
	var (
		found []sqlc.Ad
		err   error
	)
	switch {
	case opts.Publishing != nil && *opts.Publishing:
		if bounds.Ascending {
			found, err = s.queries.AdListPublishingAsc(ctx, sqlc.AdListPublishingAscParams{
				SinceID: bounds.SinceID, UntilID: bounds.UntilID, Now: now, Limit: limit,
			})
		} else {
			found, err = s.queries.AdListPublishing(ctx, sqlc.AdListPublishingParams{
				SinceID: bounds.SinceID, UntilID: bounds.UntilID, Now: now, Limit: limit,
			})
		}
	case opts.Publishing != nil:
		if bounds.Ascending {
			found, err = s.queries.AdListUnpublishedAsc(ctx, sqlc.AdListUnpublishedAscParams{
				SinceID: bounds.SinceID, UntilID: bounds.UntilID, Now: now, Limit: limit,
			})
		} else {
			found, err = s.queries.AdListUnpublished(ctx, sqlc.AdListUnpublishedParams{
				SinceID: bounds.SinceID, UntilID: bounds.UntilID, Now: now, Limit: limit,
			})
		}
	default:
		if bounds.Ascending {
			found, err = s.queries.AdListAsc(ctx, sqlc.AdListAscParams{
				SinceID: bounds.SinceID, UntilID: bounds.UntilID, Limit: limit,
			})
		} else {
			found, err = s.queries.AdList(ctx, sqlc.AdListParams{
				SinceID: bounds.SinceID, UntilID: bounds.UntilID, Limit: limit,
			})
		}
	}
	if err != nil {
		return nil, fmt.Errorf("ad: list the advertisements: %w", err)
	}
	return found, nil
}

// Update changes an advertisement.
//
// The rules are the ones of the upstream admin/ad/update endpoint: only the
// properties that the caller names change.
func (s *Service) Update(ctx context.Context, id string, sets map[string]any) (*sqlc.Ad, error) {
	params := sqlc.AdUpdateParams{ID: id}

	// The value a caller names is written, and the value it does not name
	// stays as it is: the query names every column a change may write and
	// answers each one with the value the row holds when the caller gives
	// none.
	for _, column := range adUpdatableColumns {
		value, ok := sets[column]
		if !ok {
			continue
		}
		switch column {
		case "url":
			v := value.(string)
			params.URL = &v
		case "place":
			v := value.(string)
			params.Place = &v
		case "priority":
			v := value.(string)
			params.Priority = &v
		case "ratio":
			v := value.(int32)
			params.Ratio = &v
		case "memo":
			v := value.(string)
			params.Memo = &v
		case "imageUrl":
			v := value.(string)
			params.ImageURL = &v
		case "expiresAt":
			params.ExpiresAt = value.(pgtype.Timestamptz)
		case "startsAt":
			params.StartsAt = value.(pgtype.Timestamptz)
		case "dayOfWeek":
			v := value.(int32)
			params.DayOfWeek = &v
		case "isSensitive":
			v := value.(bool)
			params.IsSensitive = &v
		}
	}

	if err := s.queries.AdUpdate(ctx, params); err != nil {
		return nil, fmt.Errorf("ad: update the advertisement: %w", err)
	}

	return s.FindByID(ctx, id)
}

// Delete takes an advertisement away.
func (s *Service) Delete(ctx context.Context, id string) error {
	if err := s.queries.AdDelete(ctx, id); err != nil {
		return fmt.Errorf("ad: delete the advertisement: %w", err)
	}
	return nil
}

// Running returns the advertisements that the instance shows at the given
// moment.
//
// The rules are the ones of the upstream MetaEntityService: an advertisement
// is shown when it has begun, when it has not ended and when the day of the
// week is one of its days.
//
// The upstream backend names no order of the advertisements, so the port keeps
// them in the order of their identifiers.
func (s *Service) Running(ctx context.Context, now time.Time) ([]sqlc.Ad, error) {
	found, err := s.queries.AdRunning(ctx, sqlc.AdRunningParams{
		Now: pgtype.Timestamptz{Time: now, Valid: true},
		Day: int32(1 << now.Weekday()),
	})
	if err != nil {
		return nil, fmt.Errorf("ad: read the advertisements: %w", err)
	}
	return found, nil
}

// Pack renders an advertisement in the packed form that the settings of the
// instance hold.
//
// The rules are the ones of the upstream MetaEntityService, which leaves the
// field of the sensitive advertisements out when it is not set.
func Pack(a sqlc.Ad) map[string]any {	out := map[string]any{
		"id":        a.ID,
		"url":       a.URL,
		"place":     a.Place,
		"ratio":     a.Ratio,
		"imageUrl":  a.ImageURL,
		"dayOfWeek": a.DayOfWeek,
	}

	if a.IsSensitive {
		out["isSensitive"] = true
	}

	return out
}
