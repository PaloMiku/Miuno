/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/systemaccount"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// adminUpdateProxyAccount changes the description of the account of the proxy.
//
// The rules are the ones of the upstream admin/update-proxy-account endpoint:
// a moderator may call it, the description of the account of the proxy
// changes, and the action is written into the log of the moderators.
func adminUpdateProxyAccount(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	description, err := optionalText(req.Params, "description")
	if err != nil {
		return nil, err
	}

	// The upstream backend accepts a description of one to fifteen hundred
	// characters, and a description that is null.
	if description.Set && !description.Null {
		if len(description.Value) < 1 || len(description.Value) > 1500 {
			return nil, apierr.NewInvalidParam()
		}
	}

	accounts := req.Deps.SystemAccounts

	proxy, err := accounts.UpdateProfile(ctx, systemaccount.KindProxy, description)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if description.Set {
		var after any
		if !description.Null {
			after = description.Value
		}
		if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "updateProxyAccountDescription", map[string]any{
			"before": nil,
			"after":  after,
		}); err != nil {
			return nil, err
		}
	}

	// The upstream backend answers with the account of the proxy, packed as
	// the account of the caller is packed.
	packed, err := req.Deps.Users.Pack(ctx, proxy, user.PackOptions{
		Schema: user.SchemaMeDetailed,
		Me:     proxy,
	})
	if err != nil {
		return nil, err
	}

	return packed, nil
}
