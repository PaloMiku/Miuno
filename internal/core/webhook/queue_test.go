/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package webhook

import (
	"context"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// recordingBackend writes the jobs it is handed down, the way a test reads
// what a service put into a queue.
type recordingBackend struct {
	queueName string
	name      string
	opts      queue.Options
	adds      int
}

func (b *recordingBackend) Add(ctx context.Context, queueName string, name string, data any, opts queue.Options) (*queue.Job, error) {
	b.queueName, b.name, b.opts = queueName, name, opts
	b.adds++
	return &queue.Job{ID: name}, nil
}

func (b *recordingBackend) Take(ctx context.Context, queueName string) (*queue.Job, error) {
	return nil, nil
}

func (b *recordingBackend) Done(ctx context.Context, queueName string, job *queue.Job, result string) error {
	return nil
}

func (b *recordingBackend) Fail(ctx context.Context, queueName string, job *queue.Job, reason string, unrecoverable bool) (bool, error) {
	return false, nil
}

func (b *recordingBackend) Counts(ctx context.Context, queueName string) (queue.Counts, error) {
	return queue.Counts{}, nil
}

func (b *recordingBackend) Jobs(ctx context.Context, queueName string, states []queue.State, limit int) ([]*queue.Job, error) {
	return nil, nil
}

func (b *recordingBackend) Job(ctx context.Context, queueName string, jobID string) (*queue.Job, error) {
	return nil, nil
}

func (b *recordingBackend) Remove(ctx context.Context, queueName string, jobID string) error {
	return nil
}

func (b *recordingBackend) Clear(ctx context.Context, queueName string, states []queue.State) error {
	return nil
}

func (b *recordingBackend) PromoteJobs(ctx context.Context, queueName string) error {
	return nil
}

func (b *recordingBackend) Close() error {
	return nil
}

// TestTheDeliveriesOfAWebhookRetryLikeTheUpstreamOnes checks that a delivery
// that the queue carries out holds the number of the attempts the upstream
// backend gives its deliveries of the webhooks: a hook that is out of reach
// for a moment comes back, instead of dying with its first failure.
func TestTheDeliveriesOfAWebhookRetryLikeTheUpstreamOnes(t *testing.T) {
	backend := &recordingBackend{}
	service := NewService(nil, nil, &config.Config{}, WithQueue(backend))
	hook := &sqlc.Webhook{
		ID:     "hook1",
		UserID: "user1",
		URL:    "https://example.test/hook",
		Secret: "secret",
		Active: true,
	}

	if err := service.enqueue(context.Background(), backend, hook, "mention", map[string]any{}); err != nil {
		t.Fatalf("put the delivery into the queue: %v", err)
	}

	if backend.adds != 1 {
		t.Fatalf("the queue held %d jobs, want the one delivery", backend.adds)
	}
	if backend.queueName != "userWebhookDeliver" {
		t.Fatalf("the delivery went into the queue %q, want userWebhookDeliver", backend.queueName)
	}
	if backend.opts.Attempts != 4 {
		t.Fatalf("the delivery carries %d attempts, want the 4 of the upstream userWebhookDeliver", backend.opts.Attempts)
	}
}
