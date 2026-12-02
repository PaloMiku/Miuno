/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package schedulqueue_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/schedulqueue"
)

// fakeBackend is a storage of the jobs of the queues that holds its jobs in
// a map and hands them out to the callers that look at them.
type fakeBackend struct {
	jobs map[string]*queue.Job
	next int
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{jobs: map[string]*queue.Job{}}
}

func (b *fakeBackend) Add(_ context.Context, _ string, name string, _ any, _ queue.Options) (*queue.Job, error) {
	b.next++
	id := strconv.Itoa(b.next)
	job := &queue.Job{ID: id, Name: name, State: queue.StateWaiting}
	b.jobs[id] = job
	return job, nil
}

func (b *fakeBackend) Take(_ context.Context, _ string) (*queue.Job, error) {
	return nil, queue.ErrNotFound
}

func (b *fakeBackend) Done(_ context.Context, _ string, _ *queue.Job, _ string) error {
	return nil
}

func (b *fakeBackend) Fail(_ context.Context, _ string, _ *queue.Job, _ string, _ bool) (bool, error) {
	return false, nil
}

func (b *fakeBackend) Counts(_ context.Context, _ string) (queue.Counts, error) {
	return queue.Counts{}, nil
}

func (b *fakeBackend) Jobs(_ context.Context, _ string, states []queue.State, limit int) ([]*queue.Job, error) {
	out := []*queue.Job{}
	for _, job := range b.jobs {
		for _, state := range states {
			if job.State != state {
				continue
			}
			out = append(out, job)
			break
		}
	}
	return out, nil
}

func (b *fakeBackend) Job(_ context.Context, _ string, jobID string) (*queue.Job, error) {
	return b.jobs[jobID], nil
}

func (b *fakeBackend) Remove(_ context.Context, _ string, jobID string) error {
	delete(b.jobs, jobID)
	return nil
}

func (b *fakeBackend) Clear(_ context.Context, _ string, _ []queue.State) error {
	b.jobs = map[string]*queue.Job{}
	return nil
}

func (b *fakeBackend) PromoteJobs(_ context.Context, _ string) error {
	return nil
}

func (b *fakeBackend) Close() error {
	return nil
}

// TestThePublicationOfADraftIsTakenAway holds that the publication of a draft
// that was changed or that was deleted waits no longer.
//
// The upstream backend takes the job of the draft away when the draft is
// changed or deleted, and puts a new one into the queue when the draft is
// scheduled for another moment. A draft whose job stays in the queue is
// published at a moment that the author has given up.
func TestThePublicationOfADraftIsTakenAway(t *testing.T) {
	ctx := context.Background()
	backend := newFakeBackend()

	moment := time.Now().Add(time.Hour)
	if err := schedulqueue.Enqueue(ctx, backend, "draft-one", moment); err != nil {
		t.Fatalf("put the publication of the first draft into the queue: %v", err)
	}
	if err := schedulqueue.Enqueue(ctx, backend, "draft-two", moment); err != nil {
		t.Fatalf("put the publication of the second draft into the queue: %v", err)
	}

	if err := schedulqueue.Clear(ctx, backend, "draft-one"); err != nil {
		t.Fatalf("take the publication of the first draft away: %v", err)
	}

	jobs, err := backend.Jobs(ctx, schedulqueue.QueuePostScheduledNote, []queue.State{
		queue.StateWaiting,
		queue.StateDelayed,
		queue.StateActive,
	}, 10)
	if err != nil {
		t.Fatalf("read the jobs of the queue: %v", err)
	}

	if len(jobs) != 1 {
		t.Fatalf("the queue holds %d jobs, and it holds the publication of the second draft alone", len(jobs))
	}
	if jobs[0].Name != "draft-two" {
		t.Fatalf("the queue holds the publication of %q, and it holds the one of the second draft", jobs[0].Name)
	}
}

// TestThePublicationOfADraftIsPutIntoTheQueue holds that the publication of
// a scheduled note waits in the queue of the scheduled notes.
//
// The upstream backend puts the publication of a scheduled note into the queue
// of the scheduled notes, and it delays it until the moment that the note was
// scheduled for.
func TestThePublicationOfADraftIsPutIntoTheQueue(t *testing.T) {
	ctx := context.Background()
	backend := newFakeBackend()

	if err := schedulqueue.Enqueue(ctx, backend, "draft-one", time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("put the publication of the draft into the queue: %v", err)
	}

	jobs, err := backend.Jobs(ctx, schedulqueue.QueuePostScheduledNote, []queue.State{
		queue.StateWaiting,
		queue.StateDelayed,
		queue.StateActive,
	}, 10)
	if err != nil {
		t.Fatalf("read the jobs of the queue: %v", err)
	}

	if len(jobs) != 1 {
		t.Fatalf("the queue holds %d jobs, and it holds the publication of the draft alone", len(jobs))
	}
	if jobs[0].Name != "draft-one" {
		t.Fatalf("the queue holds the publication of %q, and it holds the one of the draft", jobs[0].Name)
	}
}
