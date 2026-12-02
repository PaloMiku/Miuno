/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// chartsActiveUsers shows the accounts that read or wrote a note.
//
// The rules are the ones of the upstream charts/active-users endpoint.
func chartsActiveUsers(ctx context.Context, req *api.Request) (any, error) {
	return readChart(ctx, req, chart.ActiveUsers, false)
}

// chartsDrive shows the files of the drive.
//
// The rules are the ones of the upstream charts/drive endpoint.
func chartsDrive(ctx context.Context, req *api.Request) (any, error) {
	return readChart(ctx, req, chart.Drive, false)
}

// chartsNotes shows the notes of the instance.
//
// The rules are the ones of the upstream charts/notes endpoint.
func chartsNotes(ctx context.Context, req *api.Request) (any, error) {
	return readChart(ctx, req, chart.Notes, false)
}

// chartsUsers shows the accounts of the instance.
//
// The rules are the ones of the upstream charts/users endpoint.
func chartsUsers(ctx context.Context, req *api.Request) (any, error) {
	return readChart(ctx, req, chart.Users, false)
}

// chartsUserDrive shows the files of the drive of an account.
//
// The rules are the ones of the upstream charts/user/drive endpoint.
func chartsUserDrive(ctx context.Context, req *api.Request) (any, error) {
	return readChart(ctx, req, chart.PerUserDrive, true)
}

// chartsUserFollowing shows the follows of an account.
//
// The rules are the ones of the upstream charts/user/following endpoint.
func chartsUserFollowing(ctx context.Context, req *api.Request) (any, error) {
	return readChart(ctx, req, chart.PerUserFollowing, true)
}

// chartsUserNotes shows the notes of an account.
//
// The rules are the ones of the upstream charts/user/notes endpoint.
func chartsUserNotes(ctx context.Context, req *api.Request) (any, error) {
	return readChart(ctx, req, chart.PerUserNotes, true)
}

// chartsUserPv shows the visits of the profile of an account.
//
// The rules are the ones of the upstream charts/user/pv endpoint.
func chartsUserPv(ctx context.Context, req *api.Request) (any, error) {
	return readChart(ctx, req, chart.PerUserPv, true)
}

// chartsUserReactions shows the reactions that the notes of an account
// received.
//
// The rules are the ones of the upstream charts/user/reactions endpoint.
func chartsUserReactions(ctx context.Context, req *api.Request) (any, error) {
	return readChart(ctx, req, chart.PerUserReactions, true)
}

// readChart answers with the counters of a chart.
//
// The rules are the ones of the upstream endpoints of the charts: the span
// tells the width of the buckets, the limit tells how many of them the answer
// holds, and the offset tells the moment the chart ends at.
//
// The totals of the notes and of the accounts are read from the tables they
// follow, because the counters of the charts only hold the changes that this
// instance wrote down: a note or an account that was there before the counters
// followed it is not in them.
func readChart(ctx context.Context, req *api.Request, def *chart.Definition, grouped bool) (any, error) {
	span, limit, cursor, group, err := readChartParams(req, grouped)
	if err != nil {
		return nil, err
	}

	totals, err := chartTotals(ctx, req, def)
	if err != nil {
		return nil, err
	}

	return chart.NewCounter(req.Deps.Pool, def).GetWithTotals(ctx, span, limit, cursor, group, totals)
}

// chartTotals reads the numbers that the totals of a chart end at.
//
// The charts of the notes and of the accounts are the ones whose counters
// follow a table, and the other charts hold changes alone, so they have no
// total to correct.
func chartTotals(ctx context.Context, req *api.Request, def *chart.Definition) (chart.Totals, error) {
	var (
		local  int64
		remote int64
		err    error
	)
	switch def {
	case chart.Notes:
		row, countErr := req.Deps.Queries.InstanceChartTotalsNotes(ctx)
		local, remote, err = row.Local, row.Remote, countErr
	case chart.Users:
		row, countErr := req.Deps.Queries.InstanceChartTotalsUsers(ctx)
		local, remote, err = row.Local, row.Remote, countErr
	default:
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("endpoints: count what the chart of %s follows: %w", def.Name, err)
	}

	return chart.Totals{
		"local.total":  int(local),
		"remote.total": int(remote),
	}, nil
}

// readChartParams reads the parameters of the endpoints of the charts.
//
// The rules are the ones of the upstream param definitions: the span is
// needed and is either a day or an hour, the limit is between one and five
// hundred, and the offset is the moment the chart ends at.
func readChartParams(req *api.Request, grouped bool) (chart.Span, int, *time.Time, *string, error) {
	raw, present := req.Params["span"]
	if !present {
		return "", 0, nil, nil, apierr.NewInvalidParam()
	}
	name, ok := raw.(string)
	if !ok {
		return "", 0, nil, nil, apierr.NewInvalidParam()
	}
	var span chart.Span
	switch name {
	case "day":
		span = chart.SpanDay
	case "hour":
		span = chart.SpanHour
	default:
		return "", 0, nil, nil, apierr.NewInvalidParam()
	}

	limit := 30
	if raw, present := req.Params["limit"]; present {
		value, ok := raw.(float64)
		if !ok || value < 1 || value > 500 {
			return "", 0, nil, nil, apierr.NewInvalidParam()
		}
		limit = int(value)
	}

	var cursor *time.Time
	if raw, present := req.Params["offset"]; present && raw != nil {
		value, ok := raw.(float64)
		if !ok {
			return "", 0, nil, nil, apierr.NewInvalidParam()
		}
		moment := time.UnixMilli(int64(value)).UTC()
		cursor = &moment
	}

	var group *string
	if grouped {
		userID, err := requiredIDParam(req.Params, "userId")
		if err != nil {
			return "", 0, nil, nil, err
		}
		group = &userID
	}

	return span, limit, cursor, group, nil
}
