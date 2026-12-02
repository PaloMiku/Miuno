/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package queue

import (
	"math"
	"math/rand"
	"time"
)

// The bounds of the backoff of the queues of the upstream backend.
//
// The rules are the ones of the upstream function httpRelatedBackoff
// (packages/backend/src/queue/QueueProcessorService.ts), which waits a minute
// at the first attempt and holds the wait at eight hours.
const (
	// BaseBackoff is the wait before the second attempt.
	//
	// The upstream backend waits a minute before it tries a job again
	// (packages/backend/src/queue/QueueProcessorService.ts).
	BaseBackoff = time.Minute

	// MaxBackoff is the longest wait before an attempt.
	//
	// The upstream backend holds the wait at eight hours, so that a job
	// that keeps failing is not tried too often
	// (packages/backend/src/queue/QueueProcessorService.ts).
	MaxBackoff = 8 * time.Hour

	// BackoffJitter is the share of the wait that is left to chance.
	//
	// The upstream backend adds up to a fifth of the wait at random, so that
	// the jobs that failed together do not come back together
	// (packages/backend/src/queue/QueueProcessorService.ts).
	BackoffJitter = 0.2
)

// Backoff returns the wait before the next attempt of a job.
//
// The attemptsMade is the number of the attempts that were already made.
//
// The rules are the ones of the upstream function httpRelatedBackoff
// (packages/backend/src/queue/QueueProcessorService.ts): the wait grows from a
// minute by the power of two, it is held at eight hours, and up to a fifth of
// it is left to chance.
func Backoff(attemptsMade int) time.Duration {
	return BackoffJittered(attemptsMade, rand.Float64())
}

// BackoffJittered returns the wait before the next attempt of a job, with
// the share of the wait that is left to chance given by the caller.
//
// The jitter is a number between zero and one.
//
// The rules are the ones of the upstream function httpRelatedBackoff
// (packages/backend/src/queue/QueueProcessorService.ts).
func BackoffJittered(attemptsMade int, jitter float64) time.Duration {
	base := baseBackoff(attemptsMade)
	if base <= 0 {
		return 0
	}
	return base + time.Duration(math.Round(float64(base)*jitter*BackoffJitter))
}

// baseBackoff returns the wait before the next attempt of a job, without the
// share of it that is left to chance.
//
// The rules are the ones of the upstream function httpRelatedBackoff
// (packages/backend/src/queue/QueueProcessorService.ts): the wait grows from a
// minute by the power of two and is held at eight hours.
func baseBackoff(attemptsMade int) time.Duration {
	if attemptsMade < 1 {
		attemptsMade = 1
	}

	delay := float64(BaseBackoff) * (math.Pow(2, float64(attemptsMade)) - 1)
	if delay > float64(MaxBackoff) {
		return MaxBackoff
	}
	return time.Duration(delay)
}

// ShouldRetry reports whether a job that failed is to be tried again.
//
// The attempts is the number of the attempts that may be made, the
// attemptsMade is the number of the attempts that were already made, and the
// unrecoverable reports that no further attempt may recover from the failure.
//
// The rules are the ones of the upstream BullMQ
// (packages/backend/src/queue/QueueProcessorService.ts): a job that may not be
// recovered from is given up at once, and a job that used up its attempts is
// given up too.
func ShouldRetry(attempts, attemptsMade int, unrecoverable bool) bool {
	if unrecoverable {
		return false
	}
	return attemptsMade+1 < attempts
}
