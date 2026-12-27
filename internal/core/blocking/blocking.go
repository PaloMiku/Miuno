/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package blocking holds the accounts that one account does not want to see
// anything of.
//
// The upstream implementation lives in the UserBlockingService
// (packages/backend/src/core/UserBlockingService.ts).
package blocking

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/following"
	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/core/webhook"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/stream"
)

// Service keeps the blocks of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config

	// deliverer delivers the activities of the blocks to the instances of
	// the other networks, and queue holds the jobs of the hooks of them.
	deliverer Deliverer
	queue     queue.Backend
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, opts ...ServiceOption) *Service {
	s := &Service{queries: queries, pool: pool, cfg: cfg}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// ServiceOption configures a Service at construction.
type ServiceOption func(*Service)

// WithDeliverer makes the service deliver its activities through the given
// deliverer.
//
// A nil deliverer is ignored, and the service delivers nothing.
func WithDeliverer(d Deliverer) ServiceOption {
	return func(s *Service) {
		if d != nil {
			s.deliverer = d
		}
	}
}

// WithQueue makes the service put its jobs into the given queue.
//
// A nil queue is ignored, and the service runs no job of its own.
func WithQueue(backend queue.Backend) ServiceOption {
	return func(s *Service) {
		if backend != nil {
			s.queue = backend
		}
	}
}

// Block makes the blocker block the blockee.
//
// The rules are the ones of the upstream UserBlockingService.block.
func (s *Service) Block(ctx context.Context, blocker, blockee *sqlc.User) error {
	followingService := following.NewService(s.pool, s.queries, s.cfg, following.WithDeliverer(s.deliverer), following.WithQueue(s.queue))

	// The follow requests and the follows of the two accounts go away, in
	// both directions.
	if err := s.cancelRequest(ctx, blocker, blockee, false); err != nil {
		return err
	}
	if err := s.cancelRequest(ctx, blockee, blocker, false); err != nil {
		return err
	}
	if err := followingService.Unfollow(ctx, blocker, blockee, false); err != nil {
		return err
	}
	if err := followingService.Unfollow(ctx, blockee, blocker, false); err != nil {
		return err
	}

	blocking := sqlc.Blocking{
		ID:        mid.AID(time.Now()),
		BlockerID: blocker.ID,
		BlockeeID: blockee.ID,
	}
	if err := s.queries.BlockingCreate(ctx, sqlc.BlockingCreateParams{
		ID:        blocking.ID,
		BlockerID: blocker.ID,
		BlockeeID: blockee.ID,
	}); err != nil {
		return fmt.Errorf("blocking: write the block: %w", err)
	}

	s.notify(ctx, blocking, blocker, blockee, true)

	return nil
}

// Unblock makes the blocker stop blocking the blockee.
//
// The rules are the ones of the upstream UserBlockingService.unblock. A
// caller that does not block the blockee is not an error: the upstream
// backend only writes a warning.
func (s *Service) Unblock(ctx context.Context, blocker, blockee *sqlc.User) error {
	blocking, err := s.Find(ctx, blocker.ID, blockee.ID)
	if err != nil {
		return err
	}
	if blocking == nil {
		// The upstream backend warns about it and returns.
		return nil
	}

	if err := s.queries.BlockingDelete(ctx, blocking.ID); err != nil {
		return fmt.Errorf("blocking: delete the block: %w", err)
	}

	s.notify(ctx, *blocking, blocker, blockee, false)

	return nil
}

// Exists reports whether the blocker blocks the blockee.
func (s *Service) Exists(ctx context.Context, blockerID, blockeeID string) (bool, error) {
	exists, err := s.queries.BlockingExists(ctx, sqlc.BlockingExistsParams{
		BlockerID: blockerID,
		BlockeeID: blockeeID,
	})
	if err != nil {
		return false, fmt.Errorf("blocking: look up the block: %w", err)
	}
	return exists, nil
}

// Find returns the block of the blocker, or nil when there is none.
func (s *Service) Find(ctx context.Context, blockerID, blockeeID string) (*sqlc.Blocking, error) {
	blocking, err := s.queries.BlockingOf(ctx, sqlc.BlockingOfParams{
		BlockerID: blockerID,
		BlockeeID: blockeeID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("blocking: look up the block: %w", err)
	}
	return &blocking, nil
}

// ListOptions describes a request for a list of blocks.
type ListOptions struct {
	// BlockerID is the identifier of the account that blocks.
	BlockerID string
	// SinceID is the identifier of the newest block of the list.
	SinceID *string
	// UntilID is the identifier of the oldest block of the list.
	UntilID *string
	// SinceDate is the moment of the newest block of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest block of the list.
	UntilDate *time.Time
	// Limit is the number of blocks the list holds.
	Limit int
}

// List returns the blocks of the account.
//
// The pagination is the one of the upstream QueryService.makePaginationQuery.
func (s *Service) List(ctx context.Context, opts ListOptions) ([]sqlc.Blocking, error) {
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	params := sqlc.BlockingListParams{
		BlockerID: opts.BlockerID,
		SinceID:   bounds.SinceID,
		UntilID:   bounds.UntilID,
		Limit:     int32(opts.Limit),
	}

	// The list is ordered by the identifier of the block, from the newest
	// to the oldest, or the other way round when the caller asks for the
	// blocks since a moment or an identifier.
	if bounds.Ascending {
		return s.queries.BlockingListAsc(ctx, sqlc.BlockingListAscParams(params))
	}
	return s.queries.BlockingList(ctx, params)
}

// Pack renders a block.
//
// The rules are the ones of the upstream BlockingEntityService.pack.
func (s *Service) Pack(ctx context.Context, blocking sqlc.Blocking, me *sqlc.User) (map[string]any, error) {
	createdAt, err := mid.ParseAID(blocking.ID)
	if err != nil {
		return nil, fmt.Errorf("blocking: read the creation time: %w", err)
	}

	blockee, err := user.NewService(s.pool, s.queries, s.cfg).FindByID(ctx, blocking.BlockeeID)
	if err != nil {
		return nil, err
	}
	if blockee == nil {
		return nil, fmt.Errorf("blocking: the blocked account %s is gone", blocking.BlockeeID)
	}

	packed, err := user.NewService(s.pool, s.queries, s.cfg).Pack(ctx, blockee, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"id":        blocking.ID,
		"createdAt": createdAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		"blockeeId": blocking.BlockeeID,
		"blockee":   packed,
	}, nil
}

// PackMany renders a list of blocks in one batch.
//
// The blocked accounts are read and packed for the whole list rather than once
// per block, so a page costs one round of queries.
func (s *Service) PackMany(ctx context.Context, blockings []sqlc.Blocking, me *sqlc.User) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(blockings))
	if len(blockings) == 0 {
		return out, nil
	}

	ids := make([]string, 0, len(blockings))
	for _, blocking := range blockings {
		ids = append(ids, blocking.BlockeeID)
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

	for _, blocking := range blockings {
		createdAt, err := mid.ParseAID(blocking.ID)
		if err != nil {
			return nil, fmt.Errorf("blocking: read the creation time: %w", err)
		}

		blockee, ok := byID[blocking.BlockeeID]
		if !ok {
			return nil, fmt.Errorf("blocking: the blocked account %s is gone", blocking.BlockeeID)
		}

		out = append(out, map[string]any{
			"id":        blocking.ID,
			"createdAt": createdAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
			"blockeeId": blocking.BlockeeID,
			"blockee":   blockee,
		})
	}

	return out, nil
}

// cancelRequest takes back the follow request of the follower.
//
// The rules are the ones of the upstream UserBlockingService.cancelRequest.
func (s *Service) cancelRequest(ctx context.Context, follower, followee *sqlc.User, silent bool) error {
	followingService := following.NewService(s.pool, s.queries, s.cfg, following.WithDeliverer(s.deliverer), following.WithQueue(s.queue))

	request, err := followingService.FindRequest(ctx, followee.ID, follower.ID)
	if err != nil {
		return err
	}
	if request == nil {
		return nil
	}

	if deliverer := s.currentDeliverer(); deliverer != nil {
		var err error
		switch {
		case follower.IsLocal() && !followee.IsLocal():
			err = deliverer.DeliverUndoFollow(ctx, follower, followee, following.LocalFollowRequestActivityID(s.cfg, request.RequestID, request.ID))
		case follower.IsRemote() && followee.IsLocal():
			requestID := ""
			if request.RequestID != nil {
				requestID = *request.RequestID
			}
			err = deliverer.DeliverReject(ctx, follower, followee, requestID)
		}
		if err != nil {
			slog.Default().Warn("the follow request was not told to the other instance", "follower", follower.ID, "followee", followee.ID, "error", err)
		}
	}

	if err := s.queries.FollowRequestDelete(ctx, sqlc.FollowRequestDeleteParams{
		FolloweeID: followee.ID,
		FollowerID: follower.ID,
	}); err != nil {
		return fmt.Errorf("blocking: delete the follow request: %w", err)
	}

	userService := user.NewService(s.pool, s.queries, s.cfg)

	// The followee is told that its own account changed.
	packed, err := userService.Pack(ctx, followee, user.PackOptions{
		Schema: user.SchemaMeDetailed,
		Me:     followee,
	})
	if err != nil {
		return err
	}
	s.publishMain(followee.ID, "meUpdated", packed)

	if silent {
		return nil
	}

	// The follower is told that it is not followed any more.
	packed, err = userService.Pack(ctx, followee, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     follower,
	})
	if err != nil {
		return err
	}
	s.publishMain(follower.ID, "unfollow", packed)

	// The webhooks of the follower hear of the unfollow.
	if err := webhook.NewService(s.pool, s.queries, s.cfg, webhook.WithQueue(s.queue)).Notify(ctx, follower.ID, "unfollow", map[string]any{
		"user": packed,
	}); err != nil {
		return err
	}

	return nil
}

// notify tells the instance of the blocked account about the block, or about
// the taking of it back.
//
// The upstream backend tells it only when the account that blocks lives on
// this instance and the account that is blocked lives on another one: a block
// of two accounts of the instance stays on the instance, and the block that an
// account of another instance makes is told by the instance of that account.
//
// A delivery that fails may not fail the call: the row of the block is written
// already, and a client cannot tell a block that was written from one that was
// not, so an error here is a retry of a call that did its work.
//
// Source: packages/backend/src/core/UserBlockingService.ts
func (s *Service) notify(ctx context.Context, blocking sqlc.Blocking, blocker, blockee *sqlc.User, made bool) {
	deliverer := s.currentDeliverer()
	if deliverer == nil || blocker == nil || blockee == nil {
		return
	}
	if !blocker.IsLocal() || blockee.IsLocal() {
		return
	}

	var err error
	if made {
		err = deliverer.DeliverBlock(ctx, blocking, blocker, blockee)
	} else {
		err = deliverer.DeliverUnblock(ctx, blocking, blocker, blockee)
	}
	if err != nil {
		slog.Default().Warn("the block was not told to the instance of the blocked account", "blockee", blockee.ID, "error", err)
	}
}

// publishMain announces an event of the main channel to a user.
func (s *Service) publishMain(userID, eventType string, body any) {
	stream.Default.Publish(stream.Event{
		Type: "mainStream",
		Body: stream.MainStreamEvent{
			UserID: userID,
			Type:   eventType,
			Body:   body,
		},
	})
}
