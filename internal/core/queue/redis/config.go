/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package redis

import (
	"context"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/queue"
)

// NewFromConfig returns a backend that keeps the jobs of the queues in the
// Redis of the instance.
//
// The rules are the ones of the upstream config
// (packages/backend/src/config.ts): the queues use the Redis of the setting
// `redisForJobQueue`, and they fall back to the Redis of the setting
// `redis` when the configuration names none.
func NewFromConfig(cfg *config.Config) *Backend {
	options := cfg.JobQueueRedis()

	return New(Options{
		Addr:     options.Addr(),
		Password: options.Password,
		DB:       options.DB,
		Prefix:   cfg.JobQueueRedisPrefix(),
	})
}

// NewServiceFromConfig returns a service that answers about the queues of the
// instance, and that reads them from the Redis of the instance.
//
// The context is the one of the calls of the backend.
func NewServiceFromConfig(ctx context.Context, cfg *config.Config) *queue.Service {
	return queue.NewWithBackend(ctx, NewFromConfig(cfg))
}
