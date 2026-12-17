/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package fanout

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/redis/go-redis/v9"
)

// redisTimeout bounds one Redis operation of the timeline store.
const redisTimeout = time.Second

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
	// logger records the failures that the store answers by leaving the
	// timeline out of the cache.
	logger *slog.Logger
}

// NewRedisStore returns a store that keeps its timelines in the given Redis.
//
// The prefix names the instance, so that two instances that share a Redis
// do not read each other's timelines.
func NewRedisStore(client redis.UniversalClient, prefix string) *RedisStore {
	if prefix == "" {
		prefix = "miuno"
	}
	return &RedisStore{
		client: client,
		prefix: prefix,
		ttl:    24 * time.Hour,
		logger: slog.Default(),
	}
}

// WithLogger returns the store that records its failures with the given
// logger.
func (s *RedisStore) WithLogger(logger *slog.Logger) *RedisStore {
	if logger != nil {
		s.logger = logger
	}
	return s
}

// key answers the key of a timeline.
func (s *RedisStore) key(name string) string {
	return fmt.Sprintf("%s:fanout:%s", s.prefix, name)
}

func (s *RedisStore) context() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), redisTimeout)
}

// pushScript pushes a note at the front of a timeline.
//
// The late rule is checked inside the script so that two nodes that push to
// the same timeline never overwrite the list of the other. An empty late
// prefix pushes the note unconditionally.
var pushScript = redis.NewScript(`
local key = KEYS[1]
local id = ARGV[1]
local maxlen = tonumber(ARGV[2])
local ttl = tonumber(ARGV[3])
local latePrefix = ARGV[4]
if latePrefix ~= '' then
  local count = redis.call('LLEN', key)
  if count > 0 then
    local oldest = redis.call('LINDEX', key, -1)
    if string.len(oldest) < 8 then
      return 0
    end
    if string.sub(oldest, 1, 8) >= latePrefix then
      return 0
    end
  end
end
redis.call('LPUSH', key, id)
if maxlen > 0 then
  redis.call('LTRIM', key, 0, maxlen - 1)
end
redis.call('EXPIRE', key, ttl)
return 1
`)

var removeScript = redis.NewScript(`
local key = KEYS[1]
redis.call('LREM', key, 0, ARGV[1])
redis.call('EXPIRE', key, tonumber(ARGV[2]))
return 1
`)

// Push puts a note at the front of a timeline.
//
// The rules are the ones of the upstream FanoutTimelineService.push: a note
// that is late is only pushed when it is newer than the oldest note of the
// timeline, and the timeline never grows past its size.
func (s *RedisStore) Push(name, id string, maxlen int) {
	if s == nil || s.client == nil {
		return
	}
	ctx, cancel := s.context()
	defer cancel()

	latePrefix := ""
	created, err := mid.ParseAID(id)
	if err == nil && created.Before(time.Now().Add(-lateThreshold)) {
		latePrefix = mid.AIDTimePrefix(created)
	}

	ttl := int64(s.ttl.Seconds())
	if ttl <= 0 {
		ttl = 1
	}
	if err := pushScript.Run(ctx, s.client, []string{s.key(name)}, id, maxlen, ttl, latePrefix).Err(); err != nil {
		s.logger.Warn("the note was not pushed into the Redis timeline", "name", name, "error", err)
	}
}

// Get returns the identifiers of the notes of a timeline.
//
// The rules are the ones of the upstream FanoutTimelineService.get: the
// timeline is read from the newest note to the oldest one, unless the caller
// asks for the notes that are newer than a moment.
func (s *RedisStore) Get(name string, untilID, sinceID *string) []string {
	if s == nil || s.client == nil {
		return nil
	}
	ctx, cancel := s.context()
	defer cancel()

	list, err := s.client.LRange(ctx, s.key(name), 0, -1).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			s.logger.Warn("the Redis timeline was not read", "name", name, "error", err)
		}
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
	if s == nil || s.client == nil {
		return
	}
	ctx, cancel := s.context()
	defer cancel()

	ttl := int64(s.ttl.Seconds())
	if ttl <= 0 {
		ttl = 1
	}
	if err := removeScript.Run(ctx, s.client, []string{s.key(name)}, id, ttl).Err(); err != nil {
		s.logger.Warn("the note was not removed from the Redis timeline", "name", name, "error", err)
	}
}

// Purge throws a timeline away.
//
// The rules are the ones of the upstream FanoutTimelineService.purge.
func (s *RedisStore) Purge(name string) {
	if s == nil || s.client == nil {
		return
	}
	ctx, cancel := s.context()
	defer cancel()
	if err := s.client.Del(ctx, s.key(name)).Err(); err != nil {
		s.logger.Warn("the Redis timeline was not purged", "name", name, "error", err)
	}
}
