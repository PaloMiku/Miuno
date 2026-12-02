/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"time"

	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// iEndpoint answers with the account of the caller.
//
// The rules are the ones of the upstream i endpoint.
func iEndpoint(ctx context.Context, req *api.Request) (any, error) {
	caller, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if caller == nil {
		return nil, apierr.NewCredentialRequired()
	}

	service := req.Deps.Users

	profile, err := service.Profile(ctx, caller.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		// The upstream backend answers with the deleted account error when
		// the profile of the caller is gone.
		return nil, apierr.NewUserIsDeleted()
	}

	// The upstream backend remembers the day the caller signed in on.
	if err := service.RecordLogin(ctx, caller.ID, time.Now()); err != nil {
		return nil, err
	}

	// The secrets of the account are only given to a client that holds the
	// native token of the account.
	isSecure := !req.User.IsApplication

	return service.Pack(ctx, caller, user.PackOptions{
		Schema:         user.SchemaMeDetailed,
		IncludeSecrets: isSecure,
		Me:             caller,
	})
}

// emojisEndpoint answers with the custom emojis of the instance.
//
// The rules are the ones of the upstream emojis endpoint.
func emojisEndpoint(ctx context.Context, req *api.Request) (any, error) {
	service := req.Deps.Emojis

	emojis, err := service.Simple(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"emojis": emojis}, nil
}
