/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// chartsAPRequest shows the requests of the federation.
//
// The rules are the ones of the upstream charts/ap-request endpoint: the span
// tells the width of the buckets, the limit tells how many of them the answer
// holds, and the offset tells the moment the chart ends at.
//
// Source: packages/backend/src/server/api/endpoints/charts/ap-request.ts
func chartsAPRequest(ctx context.Context, req *api.Request) (any, error) {
	return readChart(ctx, req, chart.ApRequest, false)
}

// chartsFederation shows the traffic of the federation.
//
// The rules are the ones of the upstream charts/federation endpoint: the span
// tells the width of the buckets, the limit tells how many of them the answer
// holds, and the offset tells the moment the chart ends at.
//
// Source: packages/backend/src/server/api/endpoints/charts/federation.ts
func chartsFederation(ctx context.Context, req *api.Request) (any, error) {
	return readChart(ctx, req, chart.Federation, false)
}

// chartsInstance shows the traffic of one instance of the federation.
//
// The rules are the ones of the upstream charts/instance endpoint: the chart
// holds one row for every instance, and the group of the row is the name of
// the host of the instance.
//
// Source: packages/backend/src/server/api/endpoints/charts/instance.ts
func chartsInstance(ctx context.Context, req *api.Request) (any, error) {
	span, limit, cursor, _, err := readChartParams(req, false)
	if err != nil {
		return nil, err
	}

	host, err := requiredStringParam(req.Params, "host")
	if err != nil {
		return nil, err
	}
	if host == "" {
		return nil, apierr.NewInvalidParam()
	}

	return chart.NewCounter(req.Deps.Pool, chart.Instance).Get(ctx, span, limit, cursor, &host)
}
