/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// metaEndpoint answers with the settings of the instance.
//
// The rules are the ones of the upstream meta endpoint.
func metaEndpoint(ctx context.Context, req *api.Request) (any, error) {
	// The upstream parameter holds a default of true, so the detailed form
	// is the one the caller gets when it does not ask for the short one.
	detail := true
	if value, ok := req.Params.Bool("detail"); ok {
		detail = value
	}

	service := req.Deps.Meta

	if detail {
		return service.PackDetailed(ctx)
	}
	return service.Pack(ctx)
}
