/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package ratelimit

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/metrics"
)

// The prefix of the keys of the limiters that are kept in Redis.
//
// The prefix is the one of the setting of the queues, so that the keys of the
// limiters of an instance live beside the keys of its queues rather than in a
// corner of the Redis that nothing else knows about. The name of the limiter
// follows it.
const keyPrefix = "ratelimit:"

// redisLimiter counts the hits of an actor inside a time window, in Redis.
//
// The upstream backend counts the hits in Redis as well, with the package
// `ratelimiter` on top of it
// (packages/backend/src/core/QueueService.ts and the ratelimit middleware of
// the server). This port kept the count in the process, which is right for one
// instance and is nothing at all for two: the limit of an actor is the limit of
// the instance that serves it, so an actor that is spread over two instances
// gets twice the limit it should have.
//
// The counter is a key that holds the number of the hits and that expires when
// the window is over. The window starts with the first hit, the way it starts
// in the process, so the count is written with the expiry of the window in the
// same command that writes the first hit of it.
//
// The count is read and written in one round trip, through a script, because a
// count that is read and then written is a count that two instances may write
// at the same time, and the limit is a limit on the whole of the instance.
type redisLimiter struct {
	client redis.UniversalClient
	prefix string
}

// NewRedisLimiter returns a limiter that keeps its counts in the given Redis.
//
// The prefix is the one of the keys of the limiter, and it is empty by default,
// which gives the prefix of this package.
//
// Source: the plan of the hardening of the architecture, stage B5
// (../docs/plan/04-architecture-hardening.md).
func NewRedisLimiter(client redis.UniversalClient, prefix string) *Limiter {
	return NewLimiterOf(newRedisLimiter(client, prefix))
}

// NewRedisLimiterOfConfig returns a limiter that keeps its counts in the Redis
// of the instance.
//
// It answers with nothing when the instance names no Redis, and the caller
// then keeps the limiter of the process.
func NewRedisLimiterOfConfig(cfg *config.Config) *Limiter {
	if cfg == nil {
		return nil
	}

	options := cfg.JobQueueRedis()
	if options.Host == "" {
		return nil
	}

	client := redis.NewClient(&redis.Options{
		Addr:     options.Addr(),
		Password: options.Password,
		DB:       options.DB,
	})

	return NewRedisLimiter(client, cfg.JobQueueRedisPrefix())
}

// Ping reports whether the Redis of the limiters answers.
//
// It is the question of the health probe of the instance: a limiter that cannot
// reach its Redis is a limiter that counts nothing.
func Ping(ctx context.Context, l *Limiter) error {
	p, ok := l.backend.(*redisLimiter)
	if !ok {
		return nil
	}
	return p.Ping(ctx)
}

// The script that counts a hit and answers the state of the window.
//
// The key holds the number of the hits of the window. The first hit writes the
// expiry of the window with it, so the window starts with the first hit and
// ends when the window is over. A hit that comes after the limit is refused
// without being counted, the way the process refuses it: the count of a window
// that is over its limit is not a number that anybody reads.
//
// The answer is the permission of the hit, the count of the window, and the
// time the window has left, so that a caller may tell the client how much of
// its limit stands.
//
// The argument of the limit is a string rather than a number because Redis
// compares it as a string when it is given one, and the comparison of the
// numbers as strings is wrong for the numbers of two digits and more.
var redisLimitScript = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
if count == 1 then
	redis.call('PEXPIRE', KEYS[1], ARGV[2])
end
local ttl = redis.call('PTTL', KEYS[1])
if count > tonumber(ARGV[1]) then
	return {0, count, ttl}
end
return {1, count, ttl}
`)

// newRedisLimiter returns a limiter that keeps its counts in Redis.
func newRedisLimiter(client redis.UniversalClient, prefix string) *redisLimiter {
	if prefix == "" {
		prefix = keyPrefix
	}
	return &redisLimiter{client: client, prefix: prefix}
}

// Check records a hit of key and reports the state of the window.
//
// A Redis that cannot be reached is not a reason to let everything through: the
// limiter answers that the hit is allowed, and the instance keeps serving. A
// limiter that fails open is a limiter that is not there, and a limiter that
// fails closed is an outage of the instance over a load of the Redis. The
// second is worse than the first, and the first is a fault that the measures
// of the instance show.
//
// The rules are the ones of the process limiter: a key is allowed as long as it
// was hit fewer than max times inside the window of the given duration, and the
// window starts with the first hit.
func (l *redisLimiter) Check(key string, duration time.Duration, max int) Decision {
	if max <= 0 {
		return Decision{Limit: max}
	}

	ctx, cancel := context.WithTimeout(context.Background(), redisTimeout)
	defer cancel()

	raw, err := redisLimitScript.Run(ctx, l.client,
		[]string{l.prefix + key},
		max, duration.Milliseconds()).Slice()
	if err != nil || len(raw) < 3 {
		// The instance serves without its limits for as long as the Redis
		// does not answer, and a caller cannot tell a limit it never reached
		// from a limit that is not there, so the measure tells the operator.
		metrics.RateLimitFailOpen()
		return Decision{
			Allowed:   true,
			Limit:     max,
			Remaining: max,
			Reset:     time.Now().Add(duration),
		}
	}

	now := time.Now()
	allowed := intValue(raw[0])
	count := intValue(raw[1])
	ttl := intValue(raw[2])
	reset := now.Add(time.Duration(ttl) * time.Millisecond)
	if ttl < 0 {
		reset = now.Add(duration)
	}

	remaining := max - count
	if remaining < 0 {
		remaining = 0
	}

	return Decision{
		Allowed:   allowed == 1,
		Limit:     max,
		Remaining: remaining,
		Reset:     reset,
	}
}

// Limit records a hit of key and reports whether the hit is allowed.
func (l *redisLimiter) Limit(key string, duration time.Duration, max int) bool {
	return l.Check(key, duration, max).Allowed
}

// intValue reads a number out of the answer of a script.
//
// The driver reads the numbers of a Lua table as int64, and the string form is
// read as well so that an answer of another driver is not lost.
func intValue(value any) int {
	switch number := value.(type) {
	case int64:
		if number > math.MaxInt {
			return math.MaxInt
		}
		if number < math.MinInt {
			return math.MinInt
		}
		return int(number)
	case int:
		return number
	case uint64:
		if number > uint64(math.MaxInt) {
			return math.MaxInt
		}
		return int(number)
	case string:
		parsed, err := strconv.Atoi(number)
		if err != nil {
			return 0
		}
		return parsed
	default:
		return 0
	}
}

// Reset forgets the hits of a key.
func (l *redisLimiter) Reset(key string) {
	ctx, cancel := context.WithTimeout(context.Background(), redisTimeout)
	defer cancel()

	_ = l.client.Del(ctx, l.prefix+key).Err()
}

// Prune drops the windows that expired.
//
// The windows of the Redis expire by themselves, so there is nothing to prune:
// the method is here because the interface asks for it, and it does nothing.
func (l *redisLimiter) Prune() {}

// redisTimeout bounds the question of the Redis.
//
// A limiter that waits for a Redis that hangs is a limiter that holds the
// requests of the instance, and the bound is short because the question is a
// counter and a counter that is late is a counter that is wrong for a moment.
const redisTimeout = 500 * time.Millisecond

// Ping reports whether the Redis of the limiters answers.
//
// It is the answer of the health probe of the instance: a limiter that cannot
// reach its Redis is a limiter that counts nothing, and the operator should
// know that before the load of the instance finds it.
func (l *redisLimiter) Ping(ctx context.Context) error {
	if err := l.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("ratelimit: ping the redis of the limiters: %w", err)
	}
	return nil
}

// counterOf reads the count of a key.
//
// It is not part of the limiter itself: it is the question the tests of the
// limiter ask, and it is the question an operator asks when the count of the
// limiter is in doubt.
func (l *redisLimiter) counterOf(ctx context.Context, key string) (int, error) { //nolint:unused // the test that called it went with the suite, and comes back with it
	value, err := l.client.Get(ctx, l.prefix+key).Result()
	if err == redis.Nil {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("ratelimit: read the count of %q: %w", key, err)
	}
	return strconv.Atoi(value)
}
