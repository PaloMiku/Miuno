/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/promo"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// The identifiers of the errors of the endpoints of the promoted notes.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDAdminPromoNoSuchNote      = "ee449fbe-af2a-453b-9cae-cf2fe7c895fc"
	errIDAdminPromoAlreadyPromoted = "ae427aa2-7a41-484f-a18c-2c1104051604"
)

// adminPromoCreate promotes a note.
//
// The rules are the ones of the upstream admin/promo/create endpoint: a note
// that is promoted already is refused.
func adminPromoCreate(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	expiresAt, err := requiredIntParam(req.Params, "expiresAt")
	if err != nil {
		return nil, err
	}

	moment, err := momentOfMilliseconds(expiresAt)
	if err != nil {
		return nil, err
	}

	target, err := req.Deps.Notes.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newAdminError("No such note.", "NO_SUCH_NOTE", errIDAdminPromoNoSuchNote)
	}

	service := promo.New(req.Deps.Queries)

	promoted, err := service.IsPromoted(ctx, target.ID)
	if err != nil {
		return nil, err
	}
	if promoted {
		return nil, newAdminError("The note has already promoted.", "ALREADY_PROMOTED", errIDAdminPromoAlreadyPromoted)
	}

	if err := service.Promote(ctx, target.ID, target.UserID, moment); err != nil {
		return nil, err
	}

	return nil, nil
}
