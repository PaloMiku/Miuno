/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// DeliverBlock tells the instance of the blocked account that the block was
// made.
//
// The upstream backend renders the block with the identifier of the row of it
// and the address of the account that is blocked, and it delivers it to the
// inbox of that account.
//
// Source: packages/backend/src/core/UserBlockingService.ts:88
func (s *Service) DeliverBlock(ctx context.Context, blocking sqlc.Blocking, blocker, blockee *sqlc.User) error {
	return s.deliverBlockActivity(ctx, blocking, blocker, blockee, false)
}

// DeliverUnblock tells the instance of the blocked account that the block was
// taken back.
//
// The upstream backend renders the block again and wraps it in the activity of
// the taking back, so that the other instance knows which block is taken back
// by the identifier of it.
//
// Source: packages/backend/src/core/UserBlockingService.ts:180
func (s *Service) DeliverUnblock(ctx context.Context, blocking sqlc.Blocking, blocker, blockee *sqlc.User) error {
	return s.deliverBlockActivity(ctx, blocking, blocker, blockee, true)
}

// deliverBlockActivity renders the block, or the taking back of it, and
// delivers it to the inbox of the blocked account.
//
// Source: packages/backend/src/core/UserBlockingService.ts
func (s *Service) deliverBlockActivity(ctx context.Context, blocking sqlc.Blocking, blocker, blockee *sqlc.User, undone bool) error {
	deliverer := s.deliverer
	if deliverer == nil {
		return nil
	}

	// The block names the account that is blocked by the address of it, which
	// only an account of another instance holds.
	if blockee.URI == nil || *blockee.URI == "" {
		return nil
	}

	activity, err := s.renderer.RenderBlock(blocker.ID, *blockee.URI, blocking.ID)
	if err != nil {
		return err
	}

	var document = activity
	if undone {
		document = s.renderer.RenderUndo(activity, blocker.ID)
	}

	return deliverer.DeliverToUser(ctx, blocker.ID, s.renderer.AddContext(document), remoteAccountOf(blockee))
}
