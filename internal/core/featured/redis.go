/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package featured

import (
	"context"
	"log/slog"
	"sort"
	"time"

	"github.com/redis/go-redis/v9"
)

// The prefix of the keys of the rankings that are kept in Redis.
//
// The prefix is the one of the setting of the queues, so that the keys of the
// rankings of an instance live beside the keys of its queues rather than in a
// corner of the Redis that nothing else knows about. A caller that passes no
// prefix of its own gets this one.
const redisKeyPrefix = "featured:"

// redisTimeout bounds the question of the Redis.
//
// A ranking is a question of the sidebar of the client rather than of the
// timeline, so a rank that is late is a rank that is stale for a moment, and
// the bound is short because a request that waits for a Redis that hangs
// holds the request of the instance.
const redisTimeout = 500 * time.Millisecond

// redisBackend keeps the rankings in the sorted sets of Redis.
//
// The upstream implementation keeps the rankings in the sorted sets of Redis
// as well (packages/backend/src/core/FeaturedService.ts), one sorted set per
// window of a ranking, with the expiry of the window on it. This backend
// keeps the same layout: the score of a window is a ZINCRBY over the set of
// the window, and the expiry of the set is three times the length of the
// window, the way the process keeps it.
type redisBackend struct {
	client redis.UniversalClient
	prefix string
}

// Update raises the score of the element in the window of the ranking.
//
// The expiry is written with the score, because a window that nobody scores
// again is a window that the instance reads no more, and a set that holds no
// expiry outlives the windows around it by nothing but the space it takes.
func (b *redisBackend) Update(name string, window int, element string, score float64, expiresAt time.Time) {
	ctx, cancel := context.WithTimeout(context.Background(), redisTimeout)
	defer cancel()

	key := b.key(name, window)

	pipe := b.client.TxPipeline()
	pipe.ZIncrBy(ctx, key, score, element)
	pipe.ExpireAt(ctx, key, expiresAt)
	if _, err := pipe.Exec(ctx); err != nil {
		// The ranking of the window is read again on the next update of it,
		// so a write that is lost is a notice in the log rather than a
		// failure of the caller.
		slog.Default().Warn("the score of the ranking was not written", "name", name, "window", window, "error", err)
	}
}

// Ranking answers the elements of the two windows with the scores of them
// averaged, from the best to the worst one, cut at the threshold.
//
// The rules are the ones of the upstream FeaturedService.getRankingOf: the
// scores of the two windows are averaged, and the elements that share a score
// come in the reverse order of their identifiers. A window that Redis holds
// no set for is a window that scores nothing, which is the reading of an
// empty map in the process.
func (b *redisBackend) Ranking(name string, current int, previous int, threshold int) []string {
	ctx, cancel := context.WithTimeout(context.Background(), redisTimeout)
	defer cancel()

	scores := map[string]float64{}
	for _, w := range []int{current, previous} {
		elements, err := b.client.ZRangeWithScores(ctx, b.key(name, w), 0, -1).Result()
		if err != nil {
			continue
		}
		for _, element := range elements {
			id := element.Member.(string)
			if exist, ok := scores[id]; ok {
				scores[id] = (exist + element.Score) / 2
			} else {
				scores[id] = element.Score
			}
		}
	}

	out := make([]string, 0, len(scores))
	for id := range scores {
		out = append(out, id)
	}

	sort.Slice(out, func(i, j int) bool {
		if scores[out[i]] != scores[out[j]] {
			return scores[out[i]] > scores[out[j]]
		}
		return out[i] > out[j]
	})

	if threshold >= 0 && len(out) > threshold+1 {
		out = out[:threshold+1]
	}

	return out
}

// Reset throws every ranking of the store away.
//
// The upstream backend forgets the rankings of an instance through the
// command of it (packages/backend/src/server/api/endpoints/admin/delete-all-files.ts
// knows nothing of them either): the rankings are a cache of the reactions
// and nothing more, so the reset scans the keys of the rankings and deletes
// the ones it finds.
func (b *redisBackend) Reset() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pattern := b.prefix + "*"
	var cursor uint64
	for {
		keys, next, err := b.client.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return
		}
		if len(keys) > 0 {
			_ = b.client.Del(ctx, keys...).Err()
		}
		if next == 0 {
			return
		}
		cursor = next
	}
}

// key returns the name of a window of a ranking.
func (b *redisBackend) key(name string, window int) string {
	return b.prefix + name + ":" + itoa(window)
}
