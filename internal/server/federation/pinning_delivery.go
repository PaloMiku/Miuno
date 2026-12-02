/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// DeliverPinnedChange tells the followers of an account of the instance that a
// note of it was pinned, or taken out of its featured notes.
//
// The upstream backend names the collection of the featured notes of the
// account as the target of the activity and the address of the note as the
// object of it, and it delivers the activity to the followers of the account
// and to the relays that the instance federates with.
//
// Source: packages/backend/src/core/NotePiningService.ts:114
func (s *Service) DeliverPinnedChange(ctx context.Context, me *sqlc.User, note *sqlc.Note, added bool) error {
	deliverer := s.deliverer
	if deliverer == nil {
		return nil
	}

	target := instanceURL(s.cfg) + "/users/" + me.ID + "/collections/featured"
	item := instanceURL(s.cfg) + "/notes/" + note.ID

	activity := s.renderer.RenderRemove(me.ID, target, item)
	if added {
		activity = s.renderer.RenderAdd(me.ID, target, item)
	}

	document := s.renderer.AddContext(activity)
	if err := deliverer.DeliverToFollowers(ctx, me.ID, document); err != nil {
		return err
	}

	// The upstream backend hands the change of the featured notes of the
	// account to the relays of the instance as well.
	//
	// Source: packages/backend/src/core/NotePiningService.ts:114
	return s.deliverToRelaysUnconditional(ctx, me.ID, document)
}
