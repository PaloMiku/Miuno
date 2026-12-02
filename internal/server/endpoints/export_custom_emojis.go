/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/export"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// exportCustomEmojis exports the custom emojis of the instance.
//
// The rules are the ones of the upstream export-custom-emojis endpoint: the
// archive lands in the drive of the account, and the account is told about it
// with a notification.
//
// The upstream backend writes the archive in a queue of its workers, and the
// account hears of it when the worker is done. The port writes the archive in
// the process itself, so that the account hears of it right away.
func exportCustomEmojis(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Exports

	if _, err := service.CustomEmojis(ctx, export.CustomEmojisOptions{User: me}); err != nil {
		return nil, err
	}

	return nil, nil
}
