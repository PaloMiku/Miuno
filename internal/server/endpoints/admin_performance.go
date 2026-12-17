/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	goredis "github.com/redis/go-redis/v9"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/server/api"
)

const redisPingTimeout = 750 * time.Millisecond

// adminPerformance answers the runtime performance state of the instance.
//
// The answer separates the applied settings from the desired version, the
// pending reaction outbox and the cache counters. Addresses, credentials and
// raw errors stay out of the answer.
func adminPerformance(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireAdministrator(ctx, req); err != nil {
		return nil, err
	}

	desired, err := req.Deps.Queries.MetaConfigVersion(ctx)
	var desiredVersion any
	switch {
	case err == nil:
		desiredVersion = desired
	case errors.Is(err, pgx.ErrNoRows):
		desiredVersion = nil
	default:
		return nil, err
	}

	outboxRow, err := req.Deps.Queries.ReactionOutboxStatus(ctx)
	if err != nil {
		return nil, err
	}
	outbox := map[string]any{
		"pendingCount":    outboxRow.PendingCount,
		"failedCount":     outboxRow.FailedCount,
		"oldestPendingAt": optionalMoment(outboxRow.OldestPendingAt),
		"lastAppliedAt":   optionalMoment(outboxRow.LastAppliedAt),
	}

	settings := req.Deps.PerfConfig.Current()
	settingsView := map[string]any{
		"version":                           settings.Version,
		"enableFanoutTimeline":              settings.EnableFanoutTimeline,
		"enableFanoutTimelineDbFallback":    settings.EnableFanoutTimelineDBFallback,
		"perLocalUserUserTimelineCacheMax":  settings.PerLocalUserUserTimelineCacheMax,
		"perRemoteUserUserTimelineCacheMax": settings.PerRemoteUserUserTimelineCacheMax,
		"perUserHomeTimelineCacheMax":       settings.PerUserHomeTimelineCacheMax,
		"perUserListTimelineCacheMax":       settings.PerUserListTimelineCacheMax,
		"enableReactionsBuffering":          settings.EnableReactionsBuffering,
	}

	var cache any
	if req.Deps.Cache != nil {
		stats := req.Deps.Cache.Stats()
		cache = map[string]any{
			"hitsL1":       stats.HitsL1,
			"hitsL2":       stats.HitsL2,
			"misses":       stats.Misses,
			"loads":        stats.Loads,
			"errors":       stats.Errors,
			"redisErrors":  stats.RedisErrors,
			"bypassed":     stats.Bypassed,
			"merged":       stats.Merged,
			"entries":      stats.Entries,
			"bytes":        stats.Bytes,
			"redisOpen":    stats.RedisOpen,
			"redisEnabled": stats.RedisEnabled,
		}
	}

	return map[string]any{
		"sampledAt":      time.Now().UTC().Format(time.RFC3339Nano),
		"desiredVersion": desiredVersion,
		"settings":       settingsView,
		"outbox":         outbox,
		"cache":          cache,
		"redisRoles":     redisRoleStatuses(ctx, req.Deps.Config),
	}, nil
}

type redisRoleStatus struct {
	role string
	opts config.RedisOptions
}

func redisRoleStatuses(ctx context.Context, cfg *config.Config) []map[string]any {
	roles := []redisRoleStatus{}
	if cfg != nil {
		roles = []redisRoleStatus{
			{role: "redis", opts: cfg.RedisOptions()},
			{role: "redisForPubsub", opts: cfg.PubsubRedis()},
			{role: "redisForJobQueue", opts: cfg.JobQueueRedis()},
			{role: "redisForTimelines", opts: cfg.TimelinesRedis()},
			{role: "redisForReactions", opts: cfg.ReactionsRedis()},
		}
	}

	out := make([]map[string]any, len(roles))
	var wg sync.WaitGroup
	for i, role := range roles {
		i, role := i, role
		if role.opts.Host == "" {
			out[i] = map[string]any{
				"role":       role.role,
				"configured": false,
				"available":  false,
			}
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			available := pingRedisRole(ctx, role.opts)
			out[i] = map[string]any{
				"role":       role.role,
				"configured": true,
				"available":  available,
			}
		}()
	}
	wg.Wait()
	return out
}

func pingRedisRole(ctx context.Context, opts config.RedisOptions) bool {
	client := goredis.NewClient(&goredis.Options{
		Addr:         opts.Addr(),
		Password:     opts.Password,
		DB:           opts.DB,
		DialTimeout:  redisPingTimeout,
		ReadTimeout:  redisPingTimeout,
		WriteTimeout: redisPingTimeout,
		MaxRetries:   -1,
	})
	defer func() { _ = client.Close() }()

	pingCtx, cancel := context.WithTimeout(ctx, redisPingTimeout)
	defer cancel()
	return client.Ping(pingCtx).Err() == nil
}

func optionalMoment(value pgtype.Timestamptz) any {
	if !value.Valid || value.Time.IsZero() {
		return nil
	}
	return value.Time.UTC().Format(time.RFC3339)
}
