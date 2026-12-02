/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package blocking

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/following"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// Deliverer tells the instance of the account that is blocked about the block.
//
// The upstream backend renders the activity with the service
// `ApRendererService` and puts it into the queue of the delivery with the
// service `QueueService`. The port takes the deliverer from the outside, so
// that the package of the blocks does not have to know of the renderer nor of
// the queue.
//
// Source: packages/backend/src/core/UserBlockingService.ts
type Deliverer interface {
	// following is the deliverer of the relations, which the block uses to
	// take the follows away.
	following.Deliverer

	// DeliverBlock tells the instance of the blocked account that the block
	// was made.
	//
	// Source: packages/backend/src/core/UserBlockingService.ts:88
	DeliverBlock(ctx context.Context, blocking sqlc.Blocking, blocker, blockee *sqlc.User) error

	// DeliverUnblock tells the instance of the blocked account that the block
	// was taken back.
	//
	// Source: packages/backend/src/core/UserBlockingService.ts:180
	DeliverUnblock(ctx context.Context, blocking sqlc.Blocking, blocker, blockee *sqlc.User) error
}

// currentDeliverer returns the deliverer of the service.
//
// It answers with nothing when the service was built without one, and the
// delivery of the instance is off then.
func (s *Service) currentDeliverer() Deliverer {
	return s.deliverer
}
