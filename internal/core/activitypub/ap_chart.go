/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"log/slog"
	"sync"

	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/db"
)

// The counters of the requests of the federation.
//
// The upstream backend holds the chart of them in the module of the core of
// it, and the worker of the delivery and the worker of the inbox ask the
// module for it. The port takes the pool of the database from the outside,
// so that the services of the federation do not have to know how the
// instance reaches its database.
//
// Source: packages/backend/src/core/chart/charts/ap-request.ts
var (
	chartMu   sync.RWMutex
	chartPool *db.Pool
)

// SetChartPool gives the requests of the federation the pool of the database
// that their counters are written down with.
//
// The instance writes the counters of nothing when it names no pool, and the
// chart of the requests stays at zero then.
func SetChartPool(pool *db.Pool) {
	chartMu.Lock()
	defer chartMu.Unlock()

	chartPool = pool
}

// commitApRequestDelivered writes the result of a delivery down.
func commitApRequestDelivered(ctx context.Context, succeeded bool) {
	chartMu.RLock()
	pool := chartPool
	chartMu.RUnlock()

	if pool == nil {
		return
	}
	if err := chart.ApRequestDelivered(ctx, pool, succeeded); err != nil {
		slog.Default().Warn("ap: write the counter of the delivery down", "error", err)
	}
}

// commitFederationDelivered writes the result of a delivery down into the
// chart of the federation of the instance.
//
// The rules are the ones of the upstream chart of the federation: a delivery
// that the other instance answered counts the instance of it among the
// instances that were delivered to, and a delivery that failed counts it
// among the instances that the requests of the instance stalled on. The port
// names the instances in the punycode, so that an instance that the settings
// of the addresses name with a port that the scheme does not need is the
// instance that the chart counts, and not a second one beside it.
//
// Source: packages/backend/src/core/chart/charts/federation.ts,
// packages/backend/src/queue/processors/DeliverProcessorService.ts:87
func commitFederationDelivered(ctx context.Context, host string, succeeded bool) {
	chartMu.RLock()
	pool := chartPool
	chartMu.RUnlock()
	if pool == nil {
		return
	}

	if err := chart.FederationDelivered(ctx, pool, host, succeeded); err != nil {
		slog.Default().Warn("ap: write the counter of the federation down", "error", err)
	}
}

// commitFederationInbox writes an activity that the instance received down
// into the chart of the federation of the instance.
//
// The rules are the ones of the upstream chart of the federation: the
// instance that the activity came from counts among the instances that the
// instance of the port heard from.
//
// Source: packages/backend/src/core/chart/charts/federation.ts,
// packages/backend/src/queue/processors/InboxProcessorService.ts:229
func commitFederationInbox(ctx context.Context, host string) {
	chartMu.RLock()
	pool := chartPool
	chartMu.RUnlock()
	if pool == nil {
		return
	}

	if err := chart.FederationInbox(ctx, pool, host); err != nil {
		slog.Default().Warn("ap: write the counter of the federation down", "error", err)
	}
}

// commitApRequestReceived writes an activity that the instance received down.
func commitApRequestReceived(ctx context.Context) {
	chartMu.RLock()
	pool := chartPool
	chartMu.RUnlock()

	if pool == nil {
		return
	}
	if err := chart.ApRequestReceived(ctx, pool); err != nil {
		slog.Default().Warn("ap: write the counter of the inbox down", "error", err)
	}
}
