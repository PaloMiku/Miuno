/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/queue/redis"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// adminQueueDeliverDelayed counts the jobs of the delivery that wait for
// their next attempt, by the instance they go to.
//
// The rules are the ones of the upstream admin/queue/deliver-delayed endpoint:
// the answer holds the name of the host and the number of the jobs of it, and
// the hosts with the most jobs come first.
//
// Source: packages/backend/src/server/api/endpoints/admin/queue/deliver-delayed.ts
func adminQueueDeliverDelayed(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	jobs, err := delayedJobs(ctx, req, "deliver")
	if err != nil {
		return nil, err
	}

	counts := map[string]int{}
	for _, job := range jobs {
		var data struct {
			To string `json:"to"`
		}
		if err := json.Unmarshal(job.Data, &data); err != nil {
			continue
		}
		host := hostOfRelayAddress(data.To)
		if host == "" {
			continue
		}
		counts[host]++
	}

	return sortHostCounts(counts), nil
}

// adminQueueInboxDelayed counts the jobs of the inbox that wait for their
// next attempt, by the instance they come from.
//
// The rules are the ones of the upstream admin/queue/inbox-delayed endpoint:
// the answer holds the name of the host and the number of the jobs of it, and
// the hosts with the most jobs come first.
//
// Source: packages/backend/src/server/api/endpoints/admin/queue/inbox-delayed.ts
func adminQueueInboxDelayed(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	jobs, err := delayedJobs(ctx, req, "inbox")
	if err != nil {
		return nil, err
	}

	counts := map[string]int{}
	for _, job := range jobs {
		var data struct {
			Signature struct {
				KeyID string `json:"keyId"`
			} `json:"signature"`
		}
		if err := json.Unmarshal(job.Data, &data); err != nil {
			continue
		}
		host := hostOfRelayAddress(data.Signature.KeyID)
		if host == "" {
			continue
		}
		counts[host]++
	}

	return sortHostCounts(counts), nil
}

// delayedJobs returns the jobs of a queue that wait for their next attempt.
//
// The rules are the ones of the upstream QueueService: the jobs of the queues
// of the instance live in the Redis of the setting `redisForJobQueue`, and a
// queue that has no storage holds no job at all.
//
// Source: packages/backend/src/core/QueueService.ts
func delayedJobs(ctx context.Context, req *api.Request, name string) ([]*queue.Job, error) {
	backend := queueBackend(req)
	if backend == nil {
		return nil, nil
	}
	return backend.Jobs(ctx, name, []queue.State{queue.StateDelayed}, 1000)
}

// queueBackend returns the storage of the jobs of the queues of the instance.
//
// The rules are the ones of the upstream QueueService: the queues of the
// instance keep their jobs in the Redis of the setting `redisForJobQueue`.
//
// The storage of the backend of the instance is taken when it holds one, so
// that the instance opens only one connection to the Redis of the queues.
//
// A nil value means that the instance names no Redis, and the queues of the
// instance hold no job then.
//
// Source: packages/backend/src/core/QueueService.ts
func queueBackend(req *api.Request) queue.Backend {
	if req.Deps == nil {
		return nil
	}
	if req.Deps.Queue != nil {
		return req.Deps.Queue
	}
	if req.Deps.Config == nil {
		return nil
	}
	if req.Deps.Config.JobQueueRedis().Host == "" {
		return nil
	}
	return redis.NewFromConfig(req.Deps.Config)
}

// queueService returns the service that answers about the queues of the
// instance.
//
// The rules are the ones of the upstream QueueService: the service reads the
// state of the queues out of the Redis of the setting `redisForJobQueue`, and
// it answers with empty values when the instance holds no such Redis.
//
// Source: packages/backend/src/core/QueueService.ts
func queueService(ctx context.Context, req *api.Request) *queue.Service {
	backend := queueBackend(req)
	if backend == nil {
		return queue.New()
	}
	return queue.NewWithBackend(ctx, backend)
}

// sortHostCounts turns the counts of the jobs of the hosts into the answer of
// the upstream backend.
//
// The rules are the ones of the upstream admin/queue/deliver-delayed endpoint:
// the answer holds the pairs of the name of the host and the number of the
// jobs of it, and the hosts with the most jobs come first.
//
// Source: packages/backend/src/server/api/endpoints/admin/queue/deliver-delayed.ts
func sortHostCounts(counts map[string]int) []any {
	hosts := make([]string, 0, len(counts))
	for host := range counts {
		hosts = append(hosts, host)
	}

	sort.Slice(hosts, func(i, j int) bool {
		if counts[hosts[i]] != counts[hosts[j]] {
			return counts[hosts[i]] > counts[hosts[j]]
		}
		return hosts[i] < hosts[j]
	})

	out := make([]any, 0, len(hosts))
	for _, host := range hosts {
		out = append(out, []any{host, counts[host]})
	}
	return out
}
