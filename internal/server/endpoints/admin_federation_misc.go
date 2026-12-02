/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifier of the error of the endpoint that forwards a report of the
// abuse.
//
// The upstream backend declares it in the meta of the endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
//
// Source: packages/backend/src/server/api/endpoints/admin/forward-abuse-user-report.ts
const errIDNoSuchAbuseReport = "8763e21b-d9bc-40be-acf6-54c1a6986493"

// adminDriveCleanRemoteFiles returns the cleanup guard for the upstream endpoint.
func adminDriveCleanRemoteFiles(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	return nil, apierr.NewUnavailable("Automatic Drive cleanup")
}

// adminEmojiListRemote shows the custom emojis of the other instances.
//
// The rules are the ones of the upstream admin/emoji/list-remote endpoint: the
// list holds the emojis of the other instances, and the host of the parameter
// narrows it down to the emojis of one instance.
//
// Source: packages/backend/src/server/api/endpoints/admin/emoji/list-remote.ts
func adminEmojiListRemote(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireUser(ctx, req); err != nil {
		return nil, err
	}

	limit := 10
	if raw, present := req.Params["limit"]; present {
		value, ok := raw.(float64)
		if !ok || value < 1 || value > 100 {
			return nil, apierr.NewInvalidParam()
		}
		limit = int(value)
	}

	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return nil, err
	}
	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return nil, err
	}

	// The upstream backend filters the emojis on the column `host`, and the
	// emojis of the other instances are the ones whose host is not null.
	//
	// Source: packages/backend/src/server/api/endpoints/admin/emoji/list-remote.ts
	host, err := nullableStringParam(req.Params, "host")
	if err != nil {
		return nil, err
	}

	query, err := nullableStringParam(req.Params, "query")
	if err != nil {
		return nil, err
	}

	emojis, err := listRemoteEmojis(ctx, req, host, query, limit, sinceDate, untilDate)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Emojis

	out := []any{}
	for _, found := range emojis {
		out = append(out, service.PackDetailed(&emoji.Detailed{
			ID:          found.ID,
			UpdatedAt:   sqlc.Moment(found.UpdatedAt),
			Name:        found.Name,
			Aliases:     found.Aliases,
			Category:    found.Category,
			PublicURL:   found.PublicURL,
			OriginalURL: found.OriginalURL,
			Type:        found.Type,
			License:     found.License,
			IsSensitive: found.IsSensitive,
			LocalOnly:   found.LocalOnly,
			RoleIDs:     found.RoleIDs,
		}))
	}
	return out, nil
}

// adminForwardAbuseUserReport sends a report of the abuse to the instance of
// the reported account.
//
// The rules are the ones of the upstream admin/forward-abuse-user-report
// endpoint: the report has to exist, and the reported account has to live on
// another instance.
//
// Source: packages/backend/src/server/api/endpoints/admin/forward-abuse-user-report.ts
func adminForwardAbuseUserReport(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	reportID, err := requiredIDParam(req.Params, "reportId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Abuses

	report, err := service.FindByID(ctx, reportID)
	if err != nil {
		return nil, err
	}
	if report == nil {
		return nil, &apierr.APIError{
			Message:        "No such abuse report.",
			Code:           "NO_SUCH_ABUSE_REPORT",
			ID:             errIDNoSuchAbuseReport,
			Kind:           apierr.KindServer,
			HTTPStatusCode: 404,
		}
	}

	// The upstream backend refuses to forward a report of an account of the
	// instance of the port, because there is no other instance to forward it
	// to.
	//
	// Source: packages/backend/src/core/AbuseReportService.ts
	if report.TargetUserHost == nil || *report.TargetUserHost == "" {
		return nil, apierr.NewInternalError()
	}

	// The upstream backend refuses to forward a report twice, because the
	// other instance would receive it twice.
	//
	// Source: packages/backend/src/core/AbuseReportService.ts
	if report.Forwarded {
		return nil, apierr.NewInternalError()
	}

	// The report is delivered to the instance of the reported account before
	// it is marked as forwarded, so that a delivery that failed leaves the
	// report retryable.
	if err := service.Forward(ctx, report); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "forwardAbuseReport", map[string]any{
		"reportId": report.ID,
		"report":   report,
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// listRemoteEmojis returns the custom emojis of the other instances.
//
// The rules are the ones of the upstream admin/emoji/list-remote endpoint: the
// emojis of the other instances are the ones whose host is not null, and a
// host that the caller names narrows the list down to the emojis of it.
//
// Source: packages/backend/src/server/api/endpoints/admin/emoji/list-remote.ts
func listRemoteEmojis(ctx context.Context, req *api.Request, host *string, query *string, limit int, sinceDate, untilDate *time.Time) ([]*sqlc.Emoji, error) {
	var pattern *string
	if query != nil && *query != "" {
		value := "%" + likeEscape(strings.ToLower(*query)) + "%"
		pattern = &value
	}

	bounds := pagination.Resolve(pagination.Params{
		SinceDate: sinceDate,
		UntilDate: untilDate,
	})

	rows, err := req.Deps.Queries.FederationRemoteEmojis(ctx, sqlc.FederationRemoteEmojisParams{
		Host:      host,
		Pattern:   pattern,
		SinceID:   bounds.SinceID,
		UntilID:   bounds.UntilID,
		Ascending: bounds.Ascending,
		Limit:     int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("endpoints: read the emojis of the other instances: %w", err)
	}

	out := make([]*sqlc.Emoji, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}
