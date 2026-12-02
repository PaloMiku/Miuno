/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// DeliverAccountUpdate tells the followers of an account of the instance that
// the document of it changed.
//
// The upstream backend renders the document of the account and wraps it in the
// activity of the change, and it delivers the activity to the followers of the
// account and to the relays that the instance federates with.
//
// Source: packages/backend/src/core/AccountUpdateService.ts:30
func (s *Service) DeliverAccountUpdate(ctx context.Context, me *sqlc.User) error {
	deliverer := s.deliverer
	if deliverer == nil || me == nil || !me.IsLocal() {
		return nil
	}

	shape, err := s.localUserOf(ctx, me)
	if err != nil {
		return err
	}
	if shape == nil {
		return nil
	}

	document, err := s.renderer.RenderPerson(shape)
	if err != nil {
		return err
	}

	activity := s.renderer.AddContext(s.renderer.RenderUpdate(document, me.ID))
	if err := deliverer.DeliverToFollowers(ctx, me.ID, activity); err != nil {
		return err
	}

	// The upstream backend hands the change of an account to the relays of
	// the instance as well, because the relays carry the accounts of the
	// instance to the instances that follow them.
	//
	// Source: packages/backend/src/core/AccountUpdateService.ts:30
	return s.deliverToRelaysUnconditional(ctx, me.ID, activity)
}
