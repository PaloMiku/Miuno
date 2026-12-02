/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package accountmove

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/blocking"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// Deliverer tells the followers of an account of the instance that it moved.
//
// The upstream backend renders the new document of the account and the move of
// it with the service `ApRendererService`, and it delivers both with the
// service `ApDeliverManagerService`. The port takes the deliverer from the
// outside, so that the package of the moves does not have to know of the
// renderer nor of the queue.
//
// Source: packages/backend/src/core/AccountMoveService.ts:88
type Deliverer interface {
	// blocking is the deliverer of the blocks, which the move hands to the
	// service of the blocks.
	blocking.Deliverer

	// DeliverAccountUpdate tells the followers of the account that its
	// document changed, because the document of an account that moved holds
	// the address it moved to.
	//
	// Source: packages/backend/src/core/AccountMoveService.ts:88
	DeliverAccountUpdate(ctx context.Context, me *sqlc.User) error

	// DeliverMove tells the followers of the account that it moved to
	// another account.
	//
	// Source: packages/backend/src/core/AccountMoveService.ts:95
	DeliverMove(ctx context.Context, src, dst *sqlc.User) error
}

// currentDeliverer returns the deliverer of the service.
//
// It answers with nothing when the service was built without one, and the
// delivery of the instance is off then.
func (s *Service) currentDeliverer() Deliverer {
	return s.deliverer
}
