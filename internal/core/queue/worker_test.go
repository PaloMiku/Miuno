/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package queue

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeBackend is a storage of the jobs of the queues that holds its jobs in
// a list and hands them out one after the other.
type fakeBackend struct {
	mu sync.Mutex

	// waiting holds the jobs that no worker took yet.
	waiting []*Job

	// done holds the jobs that were carried out.
	done []*Job

	// failed holds the jobs that failed, with the reason of the failure.
	failed []failedJob

	// taken tells the test that a job was taken out of the queue.
	taken chan struct{}

	// leases is the number of the times the worker told the storage that it
	// is still carrying a job out.
	leases atomic.Int64

	// reclaimFailures is the number of the reclaims of the jobs of the
	// process that ran before that the storage refuses.
	reclaimFailures atomic.Int64

	// reclaims is the number of the times the jobs of the process that ran
	// before were asked for.
	reclaims atomic.Int64
}

// failedJob is a job that failed, with the reason it failed.
type failedJob struct {
	job           *Job
	reason        string
	unrecoverable bool
}

func newFakeBackend(jobs ...*Job) *fakeBackend {
	return &fakeBackend{
		waiting: jobs,
		taken:   make(chan struct{}, len(jobs)+1),
	}
}

func (b *fakeBackend) Add(_ context.Context, _ string, _ string, _ any, _ Options) (*Job, error) {
	return nil, errors.New("the fake backend holds no jobs that are put into it")
}

func (b *fakeBackend) Take(ctx context.Context, _ string) (*Job, error) {
	b.mu.Lock()
	if len(b.waiting) == 0 {
		b.mu.Unlock()
		<-ctx.Done()
		return nil, ctx.Err()
	}
	job := b.waiting[0]
	b.waiting = b.waiting[1:]
	b.mu.Unlock()

	select {
	case b.taken <- struct{}{}:
	default:
	}

	return job, nil
}

func (b *fakeBackend) Done(_ context.Context, _ string, job *Job, result string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	job.ReturnValue = result
	b.done = append(b.done, job)
	return nil
}

func (b *fakeBackend) Fail(_ context.Context, _ string, job *Job, reason string, unrecoverable bool) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.failed = append(b.failed, failedJob{job: job, reason: reason, unrecoverable: unrecoverable})
	return true, nil
}

func (b *fakeBackend) Counts(_ context.Context, _ string) (Counts, error) {
	return Counts{}, nil
}

func (b *fakeBackend) Jobs(_ context.Context, _ string, _ []State, _ int) ([]*Job, error) {
	return nil, nil
}

func (b *fakeBackend) Job(_ context.Context, _ string, _ string) (*Job, error) {
	return nil, ErrNotFound
}

func (b *fakeBackend) Remove(_ context.Context, _ string, _ string) error {
	return nil
}

func (b *fakeBackend) Clear(_ context.Context, _ string, _ []State) error {
	return nil
}

func (b *fakeBackend) PromoteJobs(_ context.Context, _ string) error {
	return nil
}

func (b *fakeBackend) Close() error {
	return nil
}

// KeepLease records that the worker of a job is still carrying it out.
func (b *fakeBackend) KeepLease(_ context.Context, _ string, _ *Job) error {
	b.leases.Add(1)
	return nil
}

// ReclaimOrphans takes the jobs of the process that ran before back, and it
// refuses the first reclaims that the test names.
func (b *fakeBackend) ReclaimOrphans(_ context.Context) (Reclaim, error) {
	b.reclaims.Add(1)
	if b.reclaimFailures.Add(-1) >= 0 {
		return Reclaim{}, errors.New("the storage is away")
	}
	return Reclaim{}, nil
}

// jobOf returns a job of the given name.
func jobOf(name string) *Job {
	return &Job{ID: name, Name: name, Data: json.RawMessage("{}")}
}

// TestWorkerFailsTheJobWhenTheHandlerPanicked holds that a panic of the
// handler of a job is a failure of the job and not the end of the process.
//
// The jobs of the inbox carry out the activities of the other instances, so a
// panic of the handler of one of them is a mistake of the port that the other
// instances may cause, and it must not take the instance with it.
func TestWorkerFailsTheJobWhenTheHandlerPanicked(t *testing.T) {
	broken := jobOf("broken")
	backend := newFakeBackend(broken)

	worker := NewWorker(backend, "inbox", func(context.Context, *Job) (string, error) {
		panic("the activity of the other instance broke the handler")
	}, WorkerOptions{Logger: discardLogger()})

	worker.carryOut(context.Background(), broken)

	backend.mu.Lock()
	defer backend.mu.Unlock()

	if len(backend.failed) != 1 {
		t.Fatalf("the job that panicked left %d failures behind, want 1", len(backend.failed))
	}
	if !strings.Contains(backend.failed[0].reason, "panicked") {
		t.Errorf("the reason of the failure is %q, want it to name the panic", backend.failed[0].reason)
	}
	if len(backend.done) != 0 {
		t.Errorf("the job that panicked was carried out %d times, want none", len(backend.done))
	}
}

// TestWorkerCarriesOutTheNextJobAfterAPanic holds that the worker keeps
// carrying out the jobs of its queue after a job panicked.
func TestWorkerCarriesOutTheNextJobAfterAPanic(t *testing.T) {
	backend := newFakeBackend(jobOf("broken"), jobOf("whole"))

	worker := NewWorker(backend, "inbox", func(_ context.Context, job *Job) (string, error) {
		if job.Name == "broken" {
			panic("the activity of the other instance broke the handler")
		}
		return "carried out", nil
	}, WorkerOptions{Concurrency: 1, Logger: discardLogger()})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- worker.Run(ctx)
	}()

	select {
	case <-backend.taken:
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("the worker took no job")
	}

	waitFor(t, 5*time.Second, func() bool {
		backend.mu.Lock()
		defer backend.mu.Unlock()
		return len(backend.done) == 1 && len(backend.failed) == 1
	})

	cancel()
	<-done

	backend.mu.Lock()
	defer backend.mu.Unlock()

	if backend.failed[0].job.Name != "broken" {
		t.Errorf("the job that failed is %q, want the job that panicked", backend.failed[0].job.Name)
	}
	if len(backend.done) != 1 || backend.done[0].Name != "whole" {
		t.Errorf("the job that was carried out is %v, want the job that did not panic", backend.done)
	}
}

// TestWorkerTellsTheStorageThatItIsStillCarryingTheJob holds that a worker
// that carries a job out for longer than a poll tells the storage that it is
// still there.
//
// The reclaim of the stalled jobs takes a job whose worker said nothing as the
// job of a worker that stopped, so a worker that says nothing about a job that
// it is still carrying out is a job that the reclaim takes out of its hands.
func TestWorkerTellsTheStorageThatItIsStillCarryingTheJob(t *testing.T) {
	backend := newFakeBackend(jobOf("slow"))

	release := make(chan struct{})
	worker := NewWorker(backend, "deliver", func(context.Context, *Job) (string, error) {
		<-release
		return "carried out", nil
	}, WorkerOptions{Logger: discardLogger()})
	worker.lease = 5 * time.Millisecond

	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.carryOut(context.Background(), jobOf("slow"))
	}()

	waitFor(t, 5*time.Second, func() bool { return backend.leases.Load() > 0 })
	close(release)
	<-done

	backend.mu.Lock()
	recorded := len(backend.done)
	backend.mu.Unlock()

	if recorded != 1 {
		t.Fatalf("the job that was carried out was recorded %d times, want 1", recorded)
	}
}

// TestHostWaitsForTheStorageBeforeItStartsTheWorkers holds that a storage
// that is away for the moment the instance starts is a storage the host asks
// again, rather than an instance that runs no worker until it is restarted by
// hand.
func TestHostWaitsForTheStorageBeforeItStartsTheWorkers(t *testing.T) {
	backend := newFakeBackend(jobOf("late"))
	backend.reclaimFailures.Store(3)

	host := NewHost(backend, HostOptions{
		Inbox:  func(context.Context, *Job) (string, error) { return "carried out", nil },
		Logger: discardLogger(),
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- host.Run(ctx) }()

	waitFor(t, 15*time.Second, func() bool {
		backend.mu.Lock()
		defer backend.mu.Unlock()
		return len(backend.done) == 1
	})

	if backend.reclaims.Load() < 3 {
		t.Fatalf("the host asked for the jobs of the process that ran before %d times, want it to ask again after the storage refused", backend.reclaims.Load())
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the host answered with the failure %v when it was asked to stop", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the host did not stop")
	}
}

// waitFor waits until the given condition holds, and it fails the test when it
// holds no sooner than the given time is out.
func waitFor(t *testing.T, limit time.Duration, condition func() bool) {
	t.Helper()

	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Fatal("the worker did not carry out the jobs of its queue in time")
}

// discardLogger returns a logger that writes nothing, so that the notices of
// the worker do not fill the output of the test.
func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(discard{}, &slog.HandlerOptions{Level: slog.LevelError}))
}

// discard is a writer that throws the notices of the logger away.
type discard struct{}

func (discard) Write(p []byte) (int, error) {
	return len(p), nil
}

// The fake backend must answer the calls of the interface of the storage of
// the jobs, and the compiler holds it to it.
var _ Backend = (*fakeBackend)(nil)
