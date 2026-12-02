/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package queue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"
)

// recordTimeout is the time the worker has to write down the result of a job
// after it was asked to stop.
const recordTimeout = 10 * time.Second

// Handler carries out the jobs of a queue.
//
// The answer is the answer of the upstream processor, which the upstream
// backend writes in the log of the queue
// (packages/backend/src/queue/processors/DeliverProcessorService.ts).
type Handler func(ctx context.Context, job *Job) (string, error)

// Worker carries out the jobs of a queue.
//
// The rules are the ones of the upstream BullMQ worker
// (packages/backend/src/queue/QueueProcessorService.ts): the worker takes
// the jobs out of the queue, it carries out no more of them at a time than
// the concurrency allows, and it does not start more of them in a second than
// the limiter allows.
type Worker struct {
	backend Backend
	queue   string
	handler Handler
	logger  *slog.Logger

	// concurrency is the number of the jobs that are carried out at a time.
	//
	// The rules are the ones of the upstream worker: the delivery carries
	// out 128 jobs at a time and the inbox 16, unless the configuration says
	// otherwise (packages/backend/src/queue/QueueProcessorService.ts).
	concurrency int

	// perSec is the number of the jobs that are started in a second.
	//
	// The rules are the ones of the upstream worker: the delivery starts 128
	// jobs in a second and the inbox 32, unless the configuration says
	// otherwise (packages/backend/src/queue/QueueProcessorService.ts).
	perSec int

	// lease is the time between the moments the worker tells the storage
	// that it is still carrying a job out.
	//
	// The tests of the worker name a short one, because a telling that comes
	// twenty seconds after the job was taken is a telling that no test waits
	// for.
	lease time.Duration

	wg sync.WaitGroup
}

// WorkerOptions are the choices of a caller that starts a worker.
type WorkerOptions struct {
	// Concurrency is the number of the jobs that are carried out at a time.
	//
	// A value of zero means the default of the worker.
	Concurrency int

	// PerSec is the number of the jobs that are started in a second.
	//
	// A value of zero means that the worker starts as many jobs as it can.
	PerSec int

	// Logger writes the notices of the worker.
	//
	// The upstream backend writes the notices of the queues in the log of
	// the backend (packages/backend/src/queue/QueueLoggerService.ts).
	Logger *slog.Logger
}

// NewWorker returns a worker that carries out the jobs of a queue.
//
// The rules are the ones of the upstream BullMQ worker
// (packages/backend/src/queue/QueueProcessorService.ts).
func NewWorker(backend Backend, queue string, handler Handler, opts WorkerOptions) *Worker {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = 1
	}

	return &Worker{
		backend:     backend,
		queue:       queue,
		handler:     handler,
		logger:      logger,
		concurrency: concurrency,
		perSec:      opts.PerSec,
		lease:       leaseInterval,
	}
}

// Concurrency returns the number of the jobs that the worker carries out at a
// time, which is also the number of the connections it waits on at a time.
func (w *Worker) Concurrency() int {
	if w == nil {
		return 0
	}
	return w.concurrency
}

// Run carries out the jobs of the queue until the context is done.
//
// The rules are the ones of the upstream BullMQ worker
// (packages/backend/src/queue/QueueProcessorService.ts): the worker waits for
// a job, carries it out, and waits for the next one.
func (w *Worker) Run(ctx context.Context) error {
	limiter := newLimiter(w.perSec)

	for i := 0; i < w.concurrency; i++ {
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			w.runOne(ctx, limiter)
		}()
	}

	w.wg.Wait()
	return ctx.Err()
}

// runOne carries out the jobs of the queue one after the other.
//
// The rules are the ones of the upstream BullMQ worker
// (packages/backend/src/queue/QueueProcessorService.ts).
//
// A queue that cannot be read is a queue that the Redis of the instance did
// not answer for, and the worker waits and asks again. It used to leave the
// loop, and the slot of the worker was then gone for the life of the process:
// a Redis that was away for a second cost the queue a worker until the next
// restart.
func (w *Worker) runOne(ctx context.Context, limiter *limiter) {
	for {
		if ctx.Err() != nil {
			return
		}

		if err := limiter.wait(ctx); err != nil {
			return
		}

		job, err := w.take(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			w.logger.Error("the queue holds no job that could be taken", "queue", w.queue, "error", err)

			if err := waitRetry(ctx, takeRetryDelay); err != nil {
				return
			}
			continue
		}

		w.carryOut(ctx, job)
	}
}

// take takes a job out of the queue.
//
// A panic of the storage of the jobs is turned into an error here, because a
// panic that leaves the goroutine of the worker ends the whole process, and
// the instance must stay up when the storage of the jobs has a mistake in it.
func (w *Worker) take(ctx context.Context) (job *Job, err error) {
	defer func() {
		rec := recover()
		if rec == nil {
			return
		}

		w.logger.Error("the storage of the jobs panicked while a job was taken",
			"queue", w.queue,
			"panic", rec,
			"stack", string(debug.Stack()),
		)
		job = nil
		err = fmt.Errorf("queue: the storage of the jobs panicked: %v", rec)
	}()

	return w.backend.Take(ctx, w.queue)
}

// takeRetryDelay is the time a worker waits before it asks a queue again that
// could not be read.
const takeRetryDelay = time.Second

// waitRetry waits for the given time, and it ends when the context is done.
func waitRetry(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// carryOut carries out one job of the queue.
//
// The rules are the ones of the upstream BullMQ worker
// (packages/backend/src/queue/QueueProcessorService.ts): a job that failed
// waits for its next attempt, unless no further attempt may recover from the
// failure.
func (w *Worker) carryOut(ctx context.Context, job *Job) {
	// A panic that leaves the goroutine of the worker ends the whole process,
	// so the panic of the writing down of the result of the job is caught
	// here as well. The job stays in the state of the running jobs then, and
	// the host takes it back when the instance starts again.
	defer func() {
		rec := recover()
		if rec == nil {
			return
		}

		w.logger.Error("the job panicked while its result was written down",
			"queue", w.queue,
			"job", job.ID,
			"panic", rec,
			"stack", string(debug.Stack()),
		)
	}()

	result, err := func() (string, error) {
		// The job tells the storage that its worker is still there while the
		// worker carries it out, so that the reclaim of the stalled jobs
		// reads a job of a worker that does not speak any more as the job of
		// a worker that stopped rather than as the job of a worker that is
		// slow.
		stop := w.keepLease(job)
		defer stop()

		return w.runHandler(ctx, job)
	}()

	recordCtx, cancel := w.recordContext(ctx)
	defer cancel()

	if err == nil {
		if err := w.backend.Done(recordCtx, w.queue, job, result); err != nil {
			w.logger.Error("the job that was carried out could not be recorded", "queue", w.queue, "job", job.ID, "error", err)
		}
		return
	}

	// The rules are the ones of the upstream BullMQ: a failure that may not
	// be recovered from is given up at once
	// (packages/backend/src/queue/processors/DeliverProcessorService.ts).
	unrecoverable := errors.Is(err, ErrUnrecoverable)

	reason := err.Error()
	if retry, err := w.backend.Fail(recordCtx, w.queue, job, reason, unrecoverable); err != nil {
		w.logger.Error("the job that failed could not be recorded", "queue", w.queue, "job", job.ID, "error", err)
		return
	} else if !retry {
		w.logger.Error("the job was given up", "queue", w.queue, "job", job.ID, "reason", reason)
		return
	}

	w.logger.Warn("the job failed and waits for its next attempt", "queue", w.queue, "job", job.ID, "reason", reason)
}

// runHandler carries out the handler of a job.
//
// A panic of the handler is turned into a failure of the job, so that the job
// waits for its next attempt and the worker carries on with the next one.
// The jobs of the inbox carry out the activities of the other instances, so
// a panic of the handler of one of them is a mistake of the port that the
// other instances may cause, and it must not take the instance with it.
//
// The upstream backend throws the mistakes of a processor as errors
// (packages/backend/src/queue/processors/DeliverProcessorService.ts), and a
// mistake that leaves the process of the backend takes the backend with it.
func (w *Worker) runHandler(ctx context.Context, job *Job) (result string, err error) {
	defer func() {
		rec := recover()
		if rec == nil {
			return
		}

		w.logger.Error("the handler of the job panicked",
			"queue", w.queue,
			"job", job.ID,
			"panic", rec,
			"stack", string(debug.Stack()),
		)
		result = ""
		err = fmt.Errorf("queue: the handler of the job panicked: %v", rec)
	}()

	return w.handler(ctx, job)
}

// keepLease tells the storage that the worker of a job is still carrying it
// out, and it answers with the function that stops the telling.
//
// The rules are the ones of the upstream BullMQ worker, whose lock of the job
// is renewed while the worker carries it out. A backend that keeps no lease
// takes no telling, and the worker carries on without one.
//
// The telling is a write of its own per job, so it is made every few seconds
// rather than with every job: the delivery queue carries a hundred and
// twenty-eight jobs at a time, and a tell with every job of it would be a
// write of its own for every delivery the instance makes.
func (w *Worker) keepLease(job *Job) func() {
	keeper, ok := w.backend.(LeaseKeeper)
	if !ok {
		return func() {}
	}

	done := make(chan struct{})
	stopped := make(chan struct{})

	interval := w.lease
	if interval <= 0 {
		interval = leaseInterval
	}

	go func() {
		defer close(stopped)

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), recordTimeout)
				err := keeper.KeepLease(ctx, w.queue, job)
				cancel()
				if err != nil {
					w.logger.Warn("the lease of the job could not be kept",
						"queue", w.queue, "job", job.ID, "error", err)
				}
			}
		}
	}()

	return func() {
		close(done)
		<-stopped
	}
}

// leaseInterval is the time between the moments a worker tells the storage
// that it is still carrying a job out.
//
// The rules are the ones of the upstream BullMQ, whose worker renews the lock
// of its job for as long as it carries it out.
const leaseInterval = 20 * time.Second

// recordContext returns the context with which the result of a job is
// written down, and the function that ends it.
//
// The rules are the ones of the upstream BullMQ worker
// (packages/backend/src/queue/QueueProcessorService.ts): the result of a job
// is written down even when the worker is asked to stop, so that the job
// leaves no trace of itself in the queue.
func (w *Worker) recordContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
}

// limiter holds the jobs back, so that no more of them start in a second
// than the limit allows.
//
// The rules are the ones of the upstream BullMQ limiter
// (packages/backend/src/queue/QueueProcessorService.ts).
type limiter struct {
	perSec int
	mu     sync.Mutex
	next   time.Time
}

// newLimiter returns a limiter that lets the given number of the jobs start
// in a second.
func newLimiter(perSec int) *limiter {
	return &limiter{perSec: perSec}
}

// wait holds the caller back until a job may start.
func (l *limiter) wait(ctx context.Context) error {
	if l.perSec <= 0 {
		return nil
	}

	l.mu.Lock()
	now := time.Now()
	if l.next.Before(now) {
		l.next = now
	}
	l.next = l.next.Add(time.Second / time.Duration(l.perSec))
	wait := l.next.Sub(now)
	l.mu.Unlock()

	if wait <= 0 {
		return nil
	}

	timer := time.NewTimer(wait)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
