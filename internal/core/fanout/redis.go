/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package fanout

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/redis/go-redis/v9"
)

// RedisStore keeps the timelines of the instance in a Redis, so that the
// nodes of it share them.
//
// The upstream backend keeps the timelines of the roles
// in the Redis of the instance (packages/backend/src/core/QueueService.ts and
// the FanoutTimelineService of it), and the port keeps them in the process
// so far. The store of the Redis is the implementation of the same contract
// as the store of the process, and the test of the contract runs against
// both of them.
type RedisStore struct {
	client redis.UniversalClient
	prefix string
	// ttl is the time a timeline lives without being written to. A timeline
	// that is never read again is of no use to anybody, and the Redis of the
	// instance holds the keys of many timelines.
	ttl time.Duration
}

// NewRedisStore returns a store that keeps its timelines in the given Redis.
//
// The prefix names the instance, so that two instances that share a Redis
// do not read each other's timelines.
func NewRedisStore(client redis.UniversalClient, prefix string) *RedisStore {
	if prefix == "" {
		prefix = "miuno"
	}
	return &RedisStore{client: client, prefix: prefix, ttl: 24 * time.Hour}
}

// key answers the key of a timeline.
func (s *RedisStore) key(name string) string {
	return fmt.Sprintf("%s:fanout:%s", s.prefix, name)
}

// Push puts a note at the front of a timeline.
//
// The rules are the ones of the upstream FanoutTimelineService.push: a note
// that is late is only pushed when it is newer than the oldest note of the
// timeline, and the timeline never grows past its size.
func (s *RedisStore) Push(name, id string, maxlen int) {
	ctx := context.Background()
	key := s.key(name)

	list, err := s.client.LRange(ctx, key, 0, -1).Result()
	if err != nil {
		return
	}

	created, err := mid.ParseAID(id)
	if err == nil && created.Before(time.Now().Add(-lateThreshold)) {
		// The note is late, so it only belongs in the timeline when it is
		// newer than the oldest note of it.
		if len(list) > 0 {
			oldest, err := mid.ParseAID(list[len(list)-1])
			if err != nil || !created.After(oldest) {
				return
			}
		}
	}

	list = append([]string{id}, list...)
	if maxlen > 0 && len(list) > maxlen {
		list = list[:maxlen]
	}

	pipe := s.client.TxPipeline()
	pipe.Del(ctx, key)
	values := make([]any, 0, len(list))
	for _, id := range list {
		values = append(values, id)
	}
	pipe.RPush(ctx, key, values...)
	pipe.Expire(ctx, key, s.ttl)
	_, _ = pipe.Exec(ctx)
}

// Get returns the identifiers of the notes of a timeline.
//
// The rules are the ones of the upstream FanoutTimelineService.get: the
// timeline is read from the newest note to the oldest one, unless the caller
// asks for the notes that are newer than a moment.
func (s *RedisStore) Get(name string, untilID, sinceID *string) []string {
	list, err := s.client.LRange(context.Background(), s.key(name), 0, -1).Result()
	if err != nil {
		return nil
	}

	out := make([]string, 0, len(list))
	for _, id := range list {
		if untilID != nil && id >= *untilID {
			continue
		}
		if sinceID != nil && id <= *sinceID {
			continue
		}
		out = append(out, id)
	}

	if sinceID != nil && untilID == nil {
		sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
		return out
	}

	sort.Slice(out, func(i, j int) bool { return out[i] > out[j] })
	return out
}

// Remove takes a note out of a timeline.
//
// The rules are the ones of the upstream FanoutTimelineService.remove.
func (s *RedisStore) Remove(name, id string) {
	ctx := context.Background()
	key := s.key(name)

	pipe := s.client.TxPipeline()
	pipe.LRem(ctx, key, 0, id)
	pipe.Expire(ctx, key, s.ttl)
	_, _ = pipe.Exec(ctx)
}

// Purge throws a timeline away.
//
// The rules are the ones of the upstream FanoutTimelineService.purge.
func (s *RedisStore) Purge(name string) {
	_ = s.client.Del(context.Background(), s.key(name)).Err()
}
