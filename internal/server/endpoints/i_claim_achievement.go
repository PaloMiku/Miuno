/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/achievement"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// iClaimAchievement gives an achievement to the account of the caller.
//
// The rules are the ones of the upstream i/claim-achievement endpoint: the
// name of the achievement has to be one of the names of the upstream backend,
// an achievement the account holds already is not given twice, and the account
// is told about it with a notification.
func iClaimAchievement(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	// The upstream backend checks the name of the achievement against the list
	// of the names of it before the handler of the endpoint runs, so that a
	// name that is not in the list is refused with the invalid parameter
	// error.
	name, ok := req.Params.String("name")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	if !achievement.IsType(name) {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Achievements
	if err := service.Create(ctx, me.ID, name); err != nil {
		return nil, err
	}

	return nil, nil
}
