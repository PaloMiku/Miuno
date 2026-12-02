/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/queue"
)

// stubBatcher is a queue that takes a list, and the test reads what it was
// handed.
type stubBatcher struct {
	queue.Backend
	many  int
	adds  int
	names []string
}

func (s *stubBatcher) Add(ctx context.Context, queueName string, name string, data any, opts queue.Options) (*queue.Job, error) {
	s.adds++
	return &queue.Job{ID: name}, nil
}

func (s *stubBatcher) AddMany(ctx context.Context, queueName string, jobs []queue.Batch, opts queue.Options) error {
	s.many++
	for _, job := range jobs {
		s.names = append(s.names, job.Name)
	}
	return nil
}

// stubSingle is a queue that takes one job at a time.
type stubSingle struct {
	queue.Backend
	adds int
}

func (s *stubSingle) Add(ctx context.Context, queueName string, name string, data any, opts queue.Options) (*queue.Job, error) {
	s.adds++
	return &queue.Job{ID: name}, nil
}

// TestTheDeliveriesOfAnActivityGoIntoTheQueueTogether checks that a queue
// that takes a list is asked for the list, and that a queue that takes one
// job at a time is asked once for each delivery.
func TestTheDeliveriesOfAnActivityGoIntoTheQueueTogether(t *testing.T) {
	jobs := []DeliverJobData{
		{To: "https://remote.example/inbox"},
		{To: "https://other.example/inbox"},
	}

	batcher := &stubBatcher{}
	q := &QueueDeliveryQueue{Backend: batcher}
	if err := q.AddDeliveries(context.Background(), jobs); err != nil {
		t.Fatalf("put the deliveries into the queue: %v", err)
	}
	if batcher.many != 1 || batcher.adds != 0 {
		t.Fatalf("the queue was asked for the list %d times and for a job %d times, want one ask for the list", batcher.many, batcher.adds)
	}
	if len(batcher.names) != 2 || batcher.names[0] != "remote.example" || batcher.names[1] != "other.example" {
		t.Fatalf("the jobs of the list are named %v, want the hosts of the inboxes", batcher.names)
	}

	single := &stubSingle{}
	q2 := &QueueDeliveryQueue{Backend: single}
	if err := q2.AddDeliveries(context.Background(), jobs); err != nil {
		t.Fatalf("put the deliveries into the queue one by one: %v", err)
	}
	if single.adds != 2 {
		t.Fatalf("the queue was asked %d times, want one ask for each delivery", single.adds)
	}
}
