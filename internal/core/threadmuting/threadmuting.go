/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package threadmuting keeps the threads that the accounts do not want to
// hear of.
//
// The upstream implementation lives in the endpoints of the notes
// (packages/backend/src/server/api/endpoints/notes/thread-muting). This port
// brings the rules of those endpoints over.
package threadmuting

import (
	"context"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// Service keeps the mutings of the threads.
type Service struct {
	queries *sqlc.Queries
	cfg     *config.Config
}

// NewService returns a Service that works on the given queries.
func NewService(queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{queries: queries, cfg: cfg}
}

// Create mutes a thread for an account.
//
// The rules are the ones of the upstream notes/thread-muting/create endpoint.
func (s *Service) Create(ctx context.Context, userID, threadID string) error {
	err := s.queries.ThreadMutingCreate(ctx, sqlc.ThreadMutingCreateParams{
		ID:       mid.AID(time.Now()),
		UserID:   userID,
		ThreadID: threadID,
	})
	if err != nil {
		return fmt.Errorf("threadmuting: write the mute: %w", err)
	}
	return nil
}

// Delete unmutes a thread for an account.
//
// The rules are the ones of the upstream notes/thread-muting/delete endpoint.
func (s *Service) Delete(ctx context.Context, userID, threadID string) error {
	err := s.queries.ThreadMutingDelete(ctx, sqlc.ThreadMutingDeleteParams{
		UserID:   userID,
		ThreadID: threadID,
	})
	if err != nil {
		return fmt.Errorf("threadmuting: delete the mute: %w", err)
	}
	return nil
}

// MutedThreadIDs answers the threads of the given identifiers that the
// account muted.
//
// The set of the muted threads of an account is read once for a page of
// statuses rather than once for each status of it, because a status asks a
// question the page already answered.
func (s *Service) MutedThreadIDs(ctx context.Context, userID string, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	if userID == "" || len(ids) == 0 {
		return out, nil
	}

	rows, err := s.queries.ThreadMutingThreadIDs(ctx, sqlc.ThreadMutingThreadIDsParams{
		UserID:    userID,
		ThreadIDs: ids,
	})
	if err != nil {
		return nil, fmt.Errorf("threadmuting: read the muted threads: %w", err)
	}
	for _, thread := range rows {
		out[thread] = true
	}

	return out, nil
}

// Exists reports whether an account muted a thread.
//
// The rules are the ones of the upstream notes/thread-muting/create endpoint.
func (s *Service) Exists(ctx context.Context, userID, threadID string) (bool, error) {
	exists, err := s.queries.ThreadMutingExists(ctx, sqlc.ThreadMutingExistsParams{
		UserID:   userID,
		ThreadID: threadID,
	})
	if err != nil {
		return false, fmt.Errorf("threadmuting: look up the mute: %w", err)
	}
	return exists, nil
}
