/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package following

import (
	"context"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// Deliverer tells the instance of the followee about the follow, and the
// instance of the follower about the answer of it.
//
// The upstream backend renders the activities with the service
// `ApRendererService` and puts them into the queue of the delivery with the
// service `QueueService`. The port takes the deliverer from the outside, so
// that the package of the relations does not have to know of the renderer nor
// of the queue.
//
// Source: packages/backend/src/core/UserFollowingService.ts
type Deliverer interface {
	// DeliverFollow asks an account of another instance to follow an account
	// of the instance, or to accept the request of the follow again.
	//
	// Source: packages/backend/src/core/UserFollowingService.ts:548
	DeliverFollow(ctx context.Context, follower, followee *sqlc.User, requestID string) error

	// DeliverUndoFollow tells the instance of the followee that the follow,
	// or the request of it, was taken back.
	//
	// Source: packages/backend/src/core/UserFollowingService.ts:405
	DeliverUndoFollow(ctx context.Context, follower, followee *sqlc.User) error

	// DeliverAccept tells the instance of the follower that its follow was
	// accepted.
	//
	// Source: packages/backend/src/core/UserFollowingService.ts:98
	DeliverAccept(ctx context.Context, follower, followee *sqlc.User, requestID string) error

	// DeliverReject tells the instance of the follower that its follow, or
	// the request of it, was turned down.
	//
	// Source: packages/backend/src/core/UserFollowingService.ts:756
	DeliverReject(ctx context.Context, follower, followee *sqlc.User, requestID string) error
}

// currentDeliverer returns the deliverer of the service.
//
// It answers with nothing when the service was built without one, and the
// delivery of the instance is off then.
func (s *Service) currentDeliverer() Deliverer {
	return s.deliverer
}

// deliver tells the other instance of a step of a relation, and keeps a
// failure of the telling out of the answer of the call.
//
// The relation is written when the telling runs, and a caller that was told
// the step failed would make the call again; the rule is the one of the note,
// whose steps after the commit may not fail the call.
func (s *Service) deliver(step string, tell func(Deliverer) error) {
	d := s.currentDeliverer()
	if d == nil {
		return
	}
	if err := tell(d); err != nil {
		logAfterWrite("tell the other instance of the "+step, err)
	}
}
