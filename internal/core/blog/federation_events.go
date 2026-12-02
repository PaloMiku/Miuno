/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package blog

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// FederationEvent is a durable snapshot of a publication change.
type FederationEvent struct {
	ID                 int64
	Token              string
	Kind               string
	Post               Post
	PreviousVisibility string
}

type federationSnapshot struct {
	Post
	PreviousVisibility string `json:"previousVisibility,omitempty"`
}

func lockedPost(ctx context.Context, q *sqlc.Queries, userID, postID string) (*Post, error) {
	row, err := q.BlogPostLock(ctx, postID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSuchPost
	}
	if err != nil {
		return nil, fmt.Errorf("blog: lock the article: %w", err)
	}
	if row.UserID != userID {
		return nil, ErrNoSuchPost
	}
	return postOf(row), nil
}

func (s *Service) recordFederationEvent(ctx context.Context, q *sqlc.Queries, kind string, post *Post, previousVisibility string) error {
	if !s.federation {
		return nil
	}
	payload, err := json.Marshal(federationSnapshot{Post: *post, PreviousVisibility: previousVisibility})
	if err != nil {
		return fmt.Errorf("blog: encode federation event: %w", err)
	}
	if err := q.BlogFederationEventCreate(ctx, sqlc.BlogFederationEventCreateParams{
		PostID: post.ID, Kind: kind, Payload: payload,
	}); err != nil {
		return fmt.Errorf("blog: record federation event: %w", err)
	}
	return nil
}

// ClaimFederationEvent claims the oldest available event for a post.
func (s *Service) ClaimFederationEvent(ctx context.Context) (*FederationEvent, error) {
	now := time.Now().UTC()
	var tokenBytes [16]byte
	if _, err := rand.Read(tokenBytes[:]); err != nil {
		return nil, fmt.Errorf("blog: create federation lease: %w", err)
	}
	token := hex.EncodeToString(tokenBytes[:])
	row, err := s.queries.BlogFederationEventClaim(ctx, sqlc.BlogFederationEventClaimParams{
		LeaseToken: &token,
		LeaseUntil: pgtype.Timestamptz{Time: now.Add(time.Minute), Valid: true},
		Now:        pgtype.Timestamptz{Time: now, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("blog: claim federation event: %w", err)
	}
	event := &FederationEvent{ID: row.ID, Token: token, Kind: row.Kind}
	var snapshot federationSnapshot
	if err := json.Unmarshal(row.Payload, &snapshot); err != nil {
		return nil, fmt.Errorf("blog: decode federation event: %w", err)
	}
	event.Post = snapshot.Post
	event.PreviousVisibility = snapshot.PreviousVisibility
	return event, nil
}

// AckFederationEvent removes an event after its deliveries have been queued.
func (s *Service) AckFederationEvent(ctx context.Context, event *FederationEvent) error {
	rows, err := s.queries.BlogFederationEventAck(ctx, sqlc.BlogFederationEventAckParams{ID: event.ID, LeaseToken: &event.Token})
	if err != nil {
		return fmt.Errorf("blog: acknowledge federation event: %w", err)
	}
	if rows != 1 {
		return errors.New("blog: federation event lease expired")
	}
	return nil
}

// ReleaseFederationEvent makes a failed event available for another attempt.
func (s *Service) ReleaseFederationEvent(ctx context.Context, event *FederationEvent) error {
	_, err := s.queries.BlogFederationEventRelease(ctx, sqlc.BlogFederationEventReleaseParams{
		ID: event.ID, LeaseToken: &event.Token, RetryAt: sqlc.At(time.Now().Add(5 * time.Second)),
	})
	if err != nil {
		return fmt.Errorf("blog: release federation event: %w", err)
	}
	return nil
}
