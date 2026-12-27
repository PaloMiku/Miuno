/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"log/slog"
	"net"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// usersShow returns the profile of a user.
//
// The upstream endpoint accepts a list of users as well, and answers with a
// list in that case.
func usersShow(ctx context.Context, req *api.Request) (any, error) {
	service := req.Deps.Users

	var me *sqlc.User
	if req.User != nil {
		var err error
		me, err = service.FindByID(ctx, req.User.ID)
		if err != nil {
			return nil, err
		}
	}

	iAmModerator := false
	if me != nil {
		var err error
		iAmModerator, err = service.IsModerator(ctx, me.ID)
		if err != nil {
			return nil, err
		}
	}

	blockingService := req.Deps.Blockings

	if raw, present := req.Params["userIds"]; present && raw != nil {
		ids, ok := raw.([]any)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		for _, item := range ids {
			if _, ok := item.(string); !ok {
				return nil, apierr.NewInvalidParam()
			}
		}
		if len(ids) == 0 {
			return []any{}, nil
		}
		if len(ids) > 100 {
			return nil, apierr.NewTooManyUserIds()
		}

		requested := make([]string, 0, len(ids))
		for _, item := range ids {
			requested = append(requested, item.(string))
		}

		found, err := service.FindByIDs(ctx, requested)
		if err != nil {
			return nil, err
		}

		// The accounts that blocked the caller are read once for the page
		// rather than once per account.
		blockers := map[string]bool{}
		if me != nil {
			ids, err := req.Deps.Queries.UserBlockerIDs(ctx, me.ID)
			if err != nil {
				return nil, err
			}
			blockers = make(map[string]bool, len(ids))
			for _, id := range ids {
				blockers[id] = true
			}
		}

		visible := make([]*sqlc.User, 0, len(found))
		for _, account := range found {
			// A suspended account is invisible for everybody but a
			// moderator.
			if account.IsSuspended && !iAmModerator {
				continue
			}
			// An account that blocked the caller is invisible for the
			// caller, the way it is invisible in the lists of the accounts.
			if blockers[account.ID] {
				continue
			}
			visible = append(visible, account)
		}

		packed, err := service.PackMany(ctx, visible, user.PackOptions{
			Schema: user.SchemaDetailed,
			Me:     me,
		})
		if err != nil {
			return nil, err
		}

		out := make([]any, 0, len(packed))
		for _, account := range packed {
			out = append(out, account)
		}
		return out, nil
	}

	var (
		account *sqlc.User
		err     error
	)

	if userID, ok := req.Params.String("userId"); ok {
		account, err = service.FindByID(ctx, userID)
	} else if username, ok := req.Params.String("username"); ok {
		username = strings.TrimSpace(username)

		// The upstream backend resolves the account of another instance when
		// the caller names the instance of it, and it looks the account of
		// this instance up otherwise.
		host, hasHost := req.Params.String("host")
		if hasHost {
			account, err = resolveRemoteUser(ctx, req, username, &host)
			if err != nil {
				// The upstream backend answers with the error of the
				// resolution when the account of the other instance could
				// not be resolved. The cause of it is written down, because
				// the answer carries no detail that helps an administrator
				// find the reason out.
				slog.Default().Error("the account of another instance was not resolved",
					"host", host, "username", username, "error", err)
				return nil, apierr.NewFailedToResolveRemoteUser()
			}
		} else {
			account, err = service.FindByUsername(ctx, username)
		}
	} else {
		return nil, apierr.NewInvalidParam()
	}
	if err != nil {
		return nil, err
	}

	if account == nil || (account.IsSuspended && !iAmModerator) {
		return nil, apierr.NewNoSuchUser()
	}

	// An account that blocked the caller is invisible for the caller, the way
	// it is invisible in the lists of the accounts.
	if me != nil {
		blocked, err := blockingService.Exists(ctx, account.ID, me.ID)
		if err != nil {
			return nil, err
		}
		if blocked {
			return nil, apierr.NewNoSuchUser()
		}
	}

	// The upstream backend counts the visit of the profile of an account of
	// another instance nowhere, because the visit of it is not a visit of the
	// instance.
	//
	// A count that fails is written into the log rather than answered: the
	// visit of a profile is not the reason the caller asked for the profile,
	// and the client cannot tell a profile that was shown from one that was
	// not, so an error here is a call the client makes again.
	if account.IsLocal() {
		// The charts of the instance count the visit of the profile.
		//
		// The upstream backend counts the visit of a visitor that is not
		// signed in apart from the visit of an account, and it counts no
		// visit of an account that looks at its own profile.
		if me == nil {
			if address := clientAddress(req.RemoteAddr); address != "" {
				if err := chart.ProfileVisitedByVisitor(ctx, req.Deps.Pool, account, address); err != nil {
					loggerOf(req).Warn("could not count the visit of the profile", "error", err)
				}
			}
		} else if me.ID != account.ID {
			if err := chart.ProfileVisitedByUser(ctx, req.Deps.Pool, account, me.ID); err != nil {
				loggerOf(req).Warn("could not count the visit of the profile", "error", err)
			}
		}
	}

	return service.Pack(ctx, account, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     me,
	})
}

// clientAddress returns the address of the caller without the port of it.
//
// The rules are the ones of the upstream ApiCallService.logIp, which keeps
// the address of the caller without the port of it.
func clientAddress(remoteAddr string) string {
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return host
	}
	return remoteAddr
}
