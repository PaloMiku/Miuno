/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// DeliverMove tells the followers of an account of the instance that it moved
// to another account.
//
// The upstream backend names the address of the account that moved as the
// object of the activity and the address of the account it moved to as the
// target of it, and it delivers the activity to the followers of the account
// that moved, which are the followers of the old account before they move with
// it.
//
// Source: packages/backend/src/core/AccountMoveService.ts:95
func (s *Service) DeliverMove(ctx context.Context, src, dst *sqlc.User) error {
	deliverer := s.deliverer
	if deliverer == nil || src == nil || dst == nil || !src.IsLocal() {
		return nil
	}

	// The move names the account it moves to by the address of it, which is
	// the address of the web for an account of this instance and the address
	// of the federation for an account of another one. The address is the one
	// the move wrote into the account that moved, so that the instance that
	// reads the activity finds the target among the accounts the account is
	// known as.
	//
	// Source: packages/backend/src/core/entities/UserEntityService.ts
	dstURI := instanceURL(s.cfg) + "/users/" + dst.ID
	if !dst.IsLocal() && dst.URI != nil && *dst.URI != "" {
		dstURI = *dst.URI
	}

	activity := s.renderer.RenderMove(src.ID, instanceURL(s.cfg)+"/users/"+src.ID, dst.ID, dstURI)
	return deliverer.DeliverToFollowers(ctx, src.ID, s.renderer.AddContext(activity))
}
