/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package promo reads and writes the promoted notes of the instance.
//
// The rules are the ones of the upstream admin/promo/create and promo/read
// endpoints (packages/backend/src/server/api/endpoints).
package promo

import (
	"context"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// Service reads and writes the promoted notes of the instance.
type Service struct {
	queries *sqlc.Queries
}

// New returns a service that reads from the given queries.
func New(queries *sqlc.Queries) *Service {
	return &Service{queries: queries}
}

// Promote makes a note a promoted one.
//
// The rules are the ones of the upstream admin/promo/create endpoint: the note
// is promoted until the given moment.
func (s *Service) Promote(ctx context.Context, noteID, userID string, expiresAt time.Time) error {
	err := s.queries.PromoNoteCreate(ctx, sqlc.PromoNoteCreateParams{
		NoteID:    noteID,
		ExpiresAt: sqlc.At(expiresAt),
		UserID:    userID,
	})
	if err != nil {
		return fmt.Errorf("promo: promote the note: %w", err)
	}
	return nil
}

// IsPromoted reports whether the note is already a promoted one.
//
// The rules are the ones of the upstream admin/promo/create endpoint, which
// refuses a note that is promoted already.
func (s *Service) IsPromoted(ctx context.Context, noteID string) (bool, error) {
	exists, err := s.queries.PromoNoteExists(ctx, noteID)
	if err != nil {
		return false, fmt.Errorf("promo: count the promoted notes: %w", err)
	}
	return exists, nil
}
