/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// adminShowModerationLogs lists the actions of the moderators.
//
// The rules are the ones of the upstream admin/show-moderation-logs endpoint:
// the list holds the actions of the moderators in the order of the pagination,
// and the kind of the action, the moderator and the text of the details narrow
// the list down.
func adminShowModerationLogs(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireAdministrator(ctx, req); err != nil {
		return nil, err
	}

	opts, err := readModerationLogListParams(req)
	if err != nil {
		return nil, err
	}

	accounts := req.Deps.Users
	service := moderationlog.NewPacker(req.Deps.Queries, accounts)

	logs, err := service.List(ctx, opts)
	if err != nil {
		return nil, err
	}

	packed, err := service.PackMany(ctx, logs)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(packed))
	for _, log := range packed {
		out = append(out, log)
	}
	return out, nil
}

// readModerationLogListParams reads the parameters of a list of the actions of
// the moderators.
//
// The rules are the ones of the upstream param definition of the
// admin/show-moderation-logs endpoint.
func readModerationLogListParams(req *api.Request) (moderationlog.ListOptions, error) {
	out := moderationlog.ListOptions{}

	limit, err := limitParam(req)
	if err != nil {
		return out, err
	}
	out.Limit = limit

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return out, err
	}
	out.SinceID = sinceID

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return out, err
	}
	out.UntilID = untilID

	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return out, err
	}
	out.SinceDate = sinceDate

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return out, err
	}
	out.UntilDate = untilDate

	kind, err := nullableStringParam(req.Params, "type")
	if err != nil {
		return out, err
	}
	out.Type = kind

	moderator, err := idParam(req.Params, "userId")
	if err != nil {
		return out, err
	}
	out.UserID = moderator

	search, err := nullableStringParam(req.Params, "search")
	if err != nil {
		return out, err
	}
	out.Search = search

	return out, nil
}
