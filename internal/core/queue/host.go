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
	"sync"
	"time"
)

// The number of the attempts to take back the jobs of the process that ran
// before this one, and the time between them.
//
// A reclaim that fails leaves the jobs in the list of the running jobs, where
// no worker takes them. The host tries again a few times, and it starts no
// worker when the jobs cannot be taken back: a worker that ran beside them
// would leave them there until the next start of the instance.
const (
	reclaimAttempts   = 3
	reclaimRetryDelay = time.Second
)

// The bounds of the wait before the host asks the storage for the jobs of the
// process that ran before it again.
//
// A storage that is away for the moment the instance starts is a storage that
// comes back, and an instance that runs no worker until an operator restarts
// it is an instance that delivers nothing for as long as nobody looks. The
// wait grows from a second and is held at half a minute.
const (
	reclaimWaitMin = time.Second
	reclaimWaitMax = 30 * time.Second
)

// The time between the sweeps of the jobs of the workers that stopped, and
// the time a job may be quiet before the sweep takes it back.
//
// The rules are the ones of the upstream BullMQ, whose check of the stalled
// jobs runs beside the workers: a worker renews the lock of its job, and a job
// whose lock is out is taken back. The worker refreshes its heartbeat every
// leaseInterval, and storage can reclaim it after six missed heartbeats.
const (
	stalledSweepInterval = time.Minute
	// StalledQuiet is how long a claim can go without a heartbeat.
	StalledQuiet = 6 * leaseInterval
)

// The numbers of the jobs that the workers of the queues carry out at a
// time, and the numbers of the jobs that they start in a second.
//
// The rules are the ones of the upstream QueueProcessorService
// (packages/backend/src/queue/QueueProcessorService.ts): the delivery carries
// out 128 jobs at a time and starts 128 of them in a second, and the inbox
// carries out 16 jobs at a time and starts 32 of them in a second.
const (
	// DeliverConcurrency is the number of the deliveries that are carried out
	// at a time.
	DeliverConcurrency = 128

	// DeliverPerSec is the number of the deliveries that are started in a
	// second.
	DeliverPerSec = 128

	// InboxConcurrency is the number of the activities that are carried out
	// at a time.
	InboxConcurrency = 16

	// InboxPerSec is the number of the activities that are started in a
	// second.
	InboxPerSec = 32

	// DBConcurrency is the number of the jobs of the database that are
	// carried out at a time.
	//
	// The upstream backend carries them out one at a time, because they
	// write into the database of the instance and they write into it in
	// the order of the work that they do.
	DBConcurrency = 1

	// DBPerSec is the number of the jobs of the database that are started in
	// a second.
	DBPerSec = 1

	// RelationshipConcurrency is the number of the jobs of the relations of
	// the accounts that are carried out at a time.
	RelationshipConcurrency = 1

	// RelationshipPerSec is the number of the jobs of the relations of the
	// accounts that are started in a second.
	RelationshipPerSec = 1

	// WebhookConcurrency is the number of the deliveries of the webhooks that
	// are carried out at a time.
	WebhookConcurrency = 4

	// WebhookPerSec is the number of the deliveries of the webhooks that are
	// started in a second.
	WebhookPerSec = 4

	// ObjectStorageConcurrency is the number of the jobs of the storage that
	// are carried out at a time.
	ObjectStorageConcurrency = 1

	// ObjectStoragePerSec is the number of the jobs of the storage that are
	// started in a second.
	ObjectStoragePerSec = 1

	// SystemConcurrency is the number of the jobs of the system that are
	// carried out at a time.
	SystemConcurrency = 1

	// SystemPerSec is the number of the jobs of the system that are started
	// in a second.
	SystemPerSec = 1

	// EndedPollNotificationConcurrency is the number of the notifications of
	// the ended polls that are carried out at a time.
	EndedPollNotificationConcurrency = 1

	// EndedPollNotificationPerSec is the number of the notifications of the
	// ended polls that are started in a second.
	EndedPollNotificationPerSec = 1

	// PostScheduledNoteConcurrency is the number of the publications of the
	// scheduled notes that are carried out at a time.
	PostScheduledNoteConcurrency = 1

	// PostScheduledNotePerSec is the number of the publications of the
	// scheduled notes that are started in a second.
	PostScheduledNotePerSec = 1
)

// Host carries out the jobs of the queues of the instance.
//
// The upstream backend holds the workers of the queues in the service
// `QueueProcessorService`, and it starts them all at once when the backend
// starts and closes them all when it stops. The port holds them in the host,
// so that the process of the instance starts the workers of the queues with
// the work of the instance and stops them with it.
//
// Source: packages/backend/src/queue/QueueProcessorService.ts
type Host struct {
	// backend is the storage of the jobs of the queues.
	backend Backend

	// workers are the workers of the queues, and they are started with the
	// host.
	workers []*Worker

	// ctx is the context that the workers of the host run under, and it is
	// done when the host is stopped.
	ctx context.Context

	// logger writes the notices of the workers.
	logger *slog.Logger

	// wg waits for the workers to stop.
	wg sync.WaitGroup

	// cancel stops the workers of the host.
	//
	// It is made when the host is made, so that the host may be stopped
	// before it is run.
	cancel context.CancelFunc
}

// HostOptions are the choices of a caller that starts the workers of the
// queues of the instance.
type HostOptions struct {
	// Deliver carries out the deliveries of the instance.
	//
	// A nil value means that the instance carries out no delivery.
	Deliver Handler

	// Inbox carries out the activities that the instance receives.
	//
	// A nil value means that the instance carries out no activity.
	Inbox Handler

	// DeliverConcurrency is the number of the deliveries that are carried out
	// at a time.
	//
	// A value of zero means the number of the upstream backend.
	DeliverConcurrency int

	// DeliverPerSec is the number of the deliveries that are started in a
	// second.
	//
	// A value of zero means the number of the upstream backend.
	DeliverPerSec int

	// InboxConcurrency is the number of the activities that are carried out
	// at a time.
	//
	// A value of zero means the number of the upstream backend.
	InboxConcurrency int

	// InboxPerSec is the number of the activities that are started in a
	// second.
	//
	// A value of zero means the number of the upstream backend.
	InboxPerSec int

	// DB carries out the jobs that write into the database of the instance.
	//
	// A nil value means that the instance carries out no such job.
	DB Handler

	// DBConcurrency is the number of the jobs of the database that are
	// carried out at a time.
	//
	// A value of zero means the number of the upstream backend.
	DBConcurrency int

	// DBPerSec is the number of the jobs of the database that are started in
	// a second.
	//
	// A value of zero means the number of the upstream backend.
	DBPerSec int

	// Relationship carries out the jobs that change the relations of the
	// accounts of the instance.
	//
	// A nil value means that the instance carries out no such job.
	Relationship Handler

	// RelationshipConcurrency is the number of the jobs of the relations of
	// the accounts that are carried out at a time.
	//
	// A value of zero means the number of the upstream backend.
	RelationshipConcurrency int

	// RelationshipPerSec is the number of the jobs of the relations of the
	// accounts that are started in a second.
	//
	// A value of zero means the number of the upstream backend.
	RelationshipPerSec int

	// UserWebhookDeliver carries out the deliveries of the webhooks of the
	// accounts.
	//
	// A nil value means that the instance carries out no such delivery.
	UserWebhookDeliver Handler

	// PostScheduledNote publishes the notes that were written to be
	// published later.
	//
	// A nil value means that the instance carries out no such publication.
	PostScheduledNote Handler

	// PostScheduledNoteConcurrency is the number of the publications of the
	// scheduled notes that are carried out at a time.
	//
	// A value of zero means the number of the upstream backend.
	PostScheduledNoteConcurrency int

	// PostScheduledNotePerSec is the number of the publications of the
	// scheduled notes that are started in a second.
	//
	// A value of zero means the number of the upstream backend.
	PostScheduledNotePerSec int

	// EndedPollNotification tells the accounts that voted for a poll that
	// it is over.
	//
	// A nil value means that the instance carries out no such notification.
	EndedPollNotification Handler

	// EndedPollNotificationConcurrency is the number of the notifications of
	// the ended polls that are carried out at a time.
	//
	// A value of zero means the number of the upstream backend.
	EndedPollNotificationConcurrency int

	// EndedPollNotificationPerSec is the number of the notifications of the
	// ended polls that are started in a second.
	//
	// A value of zero means the number of the upstream backend.
	EndedPollNotificationPerSec int

	// System carries out the jobs of the instance that run at the moments
	// of the day that the upstream backend names them at.
	//
	// A nil value means that the instance carries out no such job.
	System Handler

	// SystemConcurrency is the number of the jobs of the system that are
	// carried out at a time.
	//
	// A value of zero means the number of the upstream backend.
	SystemConcurrency int

	// SystemPerSec is the number of the jobs of the system that are started
	// in a second.
	//
	// A value of zero means the number of the upstream backend.
	SystemPerSec int

	// ObjectStorage carries out the jobs that change the objects of the
	// storage of the instance.
	//
	// A nil value means that the instance carries out no such job.
	ObjectStorage Handler

	// ObjectStorageConcurrency is the number of the jobs of the storage that
	// are carried out at a time.
	//
	// A value of zero means the number of the upstream backend.
	ObjectStorageConcurrency int

	// ObjectStoragePerSec is the number of the jobs of the storage that are
	// started in a second.
	//
	// A value of zero means the number of the upstream backend.
	ObjectStoragePerSec int

	// SystemWebhookDeliver carries out the deliveries of the webhooks of the
	// instance.
	//
	// A nil value means that the instance carries out no such delivery.
	SystemWebhookDeliver Handler

	// WebhookConcurrency is the number of the deliveries of the webhooks
	// that are carried out at a time.
	//
	// A value of zero means the number of the upstream backend.
	WebhookConcurrency int

	// WebhookPerSec is the number of the deliveries of the webhooks that are
	// started in a second.
	//
	// A value of zero means the number of the upstream backend.
	WebhookPerSec int

	// Logger writes the notices of the workers.
	Logger *slog.Logger
}

// NewHost returns a host that carries out the jobs of the queues of the
// instance.
//
// The host holds a worker for every queue whose handler it was given, so that
// the instance runs no worker of a queue that it does nothing with.
//
// The rules are the ones of the upstream QueueProcessorService
// (packages/backend/src/queue/QueueProcessorService.ts).
func NewHost(backend Backend, opts HostOptions) *Host {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	host := &Host{
		backend: backend,
		logger:  logger,
	}
	host.ctx, host.cancel = context.WithCancel(context.Background())

	if opts.Deliver != nil {
		host.workers = append(host.workers, NewWorker(backend, "deliver", opts.Deliver, WorkerOptions{
			Concurrency: pick(opts.DeliverConcurrency, DeliverConcurrency),
			PerSec:      pick(opts.DeliverPerSec, DeliverPerSec),
			Logger:      logger,
		}))
	}

	if opts.Inbox != nil {
		host.workers = append(host.workers, NewWorker(backend, "inbox", opts.Inbox, WorkerOptions{
			Concurrency: pick(opts.InboxConcurrency, InboxConcurrency),
			PerSec:      pick(opts.InboxPerSec, InboxPerSec),
			Logger:      logger,
		}))
	}

	if opts.DB != nil {
		host.workers = append(host.workers, NewWorker(backend, "db", opts.DB, WorkerOptions{
			Concurrency: pick(opts.DBConcurrency, DBConcurrency),
			PerSec:      pick(opts.DBPerSec, DBPerSec),
			Logger:      logger,
		}))
	}

	if opts.Relationship != nil {
		host.workers = append(host.workers, NewWorker(backend, "relationship", opts.Relationship, WorkerOptions{
			Concurrency: pick(opts.RelationshipConcurrency, RelationshipConcurrency),
			PerSec:      pick(opts.RelationshipPerSec, RelationshipPerSec),
			Logger:      logger,
		}))
	}

	if opts.UserWebhookDeliver != nil {
		host.workers = append(host.workers, NewWorker(backend, "userWebhookDeliver", opts.UserWebhookDeliver, WorkerOptions{
			Concurrency: pick(opts.WebhookConcurrency, WebhookConcurrency),
			PerSec:      pick(opts.WebhookPerSec, WebhookPerSec),
			Logger:      logger,
		}))
	}

	if opts.PostScheduledNote != nil {
		host.workers = append(host.workers, NewWorker(backend, "postScheduledNote", opts.PostScheduledNote, WorkerOptions{
			Concurrency: pick(opts.PostScheduledNoteConcurrency, PostScheduledNoteConcurrency),
			PerSec:      pick(opts.PostScheduledNotePerSec, PostScheduledNotePerSec),
			Logger:      logger,
		}))
	}

	if opts.EndedPollNotification != nil {
		host.workers = append(host.workers, NewWorker(backend, "endedPollNotification", opts.EndedPollNotification, WorkerOptions{
			Concurrency: pick(opts.EndedPollNotificationConcurrency, EndedPollNotificationConcurrency),
			PerSec:      pick(opts.EndedPollNotificationPerSec, EndedPollNotificationPerSec),
			Logger:      logger,
		}))
	}

	if opts.System != nil {
		host.workers = append(host.workers, NewWorker(backend, "system", opts.System, WorkerOptions{
			Concurrency: pick(opts.SystemConcurrency, SystemConcurrency),
			PerSec:      pick(opts.SystemPerSec, SystemPerSec),
			Logger:      logger,
		}))
	}

	if opts.ObjectStorage != nil {
		host.workers = append(host.workers, NewWorker(backend, "objectStorage", opts.ObjectStorage, WorkerOptions{
			Concurrency: pick(opts.ObjectStorageConcurrency, ObjectStorageConcurrency),
			PerSec:      pick(opts.ObjectStoragePerSec, ObjectStoragePerSec),
			Logger:      logger,
		}))
	}

	if opts.SystemWebhookDeliver != nil {
		host.workers = append(host.workers, NewWorker(backend, "systemWebhookDeliver", opts.SystemWebhookDeliver, WorkerOptions{
			Concurrency: pick(opts.WebhookConcurrency, WebhookConcurrency),
			PerSec:      pick(opts.WebhookPerSec, WebhookPerSec),
			Logger:      logger,
		}))
	}

	return host
}

// pick returns the number that the caller named, or the number of the
// upstream backend when the caller named none.
//
// The rules are the ones of the upstream QueueProcessorService
// (packages/backend/src/queue/QueueProcessorService.ts): the configuration
// of the instance names the numbers, and the numbers of the upstream backend
// are the ones that are used when it names none.
func pick(value, fallback int) int {
	if value <= 0 {
		return fallback
	}
	return value
}

// Workers returns the workers of the host.
//
// It answers with the workers of the queues that the instance carries out.
func (h *Host) Workers() []*Worker {
	if h == nil {
		return nil
	}
	return h.workers
}

// Concurrency returns the number of the jobs that the workers of the host
// carry out at a time.
//
// It is the number of the polls that wait for a job at a time, which is the
// number of the connections that the polls of the instance hold at a time.
func (h *Host) Concurrency() int {
	if h == nil {
		return 0
	}

	total := 0
	for _, w := range h.workers {
		total += w.Concurrency()
	}
	return total
}

// Run carries out the jobs of the queues of the instance until the context is
// done.
//
// The rules are the ones of the upstream QueueProcessorService.start: the
// workers of all the queues run at once, and the host waits for all of them
// to stop.
//
// The error of the context is not an error of the host, so the host answers
// with nothing when the instance asks it to stop.
//
// A host that cannot take back the jobs of the process that ran before it
// asks the storage again rather than starting no worker at all, because the
// storage that is away for the moment the instance starts is the storage that
// comes back: an instance that runs no worker until an operator restarts it
// is an instance that delivers nothing for as long as nobody looks. The jobs
// of the process that ran before are taken back before any worker of this one
// takes a job.
//
// Source: packages/backend/src/queue/QueueProcessorService.ts
func (h *Host) Run(ctx context.Context) error {
	if h == nil {
		return nil
	}

	// The workers of the host run under the context of the host, so that
	// the host may stop them without the caller of it stopping the context
	// of the instance.
	runCtx, cancel := context.WithCancel(h.ctx)
	defer cancel()

	go func() {
		select {
		case <-ctx.Done():
			cancel()
		case <-runCtx.Done():
		}
	}()

	// The jobs of the process that ran before this one are taken back before
	// any worker of this one takes a job. A worker of this one that took a job
	// first would put it into the list of the running jobs, and the reclaim
	// would read it as the job of a process that stopped and put it back into
	// the waiting list while this one carried it out.
	if err := h.reclaimUntilReady(runCtx); err != nil {
		return err
	}

	for _, worker := range h.workers {
		w := worker
		h.wg.Add(1)
		go func() {
			defer h.wg.Done()
			if err := w.Run(runCtx); err != nil && !errors.Is(err, context.Canceled) {
				h.logger.Error("the worker of the queue stopped", "queue", w.queue, "error", err)
			}
		}()
	}

	// The jobs of the workers that stopped are taken back while the workers
	// of this host run, because a process that runs for weeks does not start
	// again: a job that its worker left behind waits for as long as the
	// process runs without the sweep.
	h.wg.Add(1)
	go func() {
		defer h.wg.Done()
		h.sweepStalled(runCtx)
	}()

	h.wg.Wait()
	return nil
}

// sweepStalled takes the jobs of the workers that stopped saying that they
// are alive back into their queues, until the context is done.
func (h *Host) sweepStalled(ctx context.Context) {
	reclaimer, ok := h.backend.(StalledReclaimer)
	if !ok {
		return
	}

	ticker := time.NewTicker(stalledSweepInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			result, err := reclaimer.ReclaimStalled(ctx, StalledQuiet)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				h.logger.Warn("the jobs of the workers that stopped could not be taken back", "error", err)
				continue
			}
			if result.Requeued > 0 || result.Abandoned > 0 {
				h.logger.Warn("the jobs of the workers that stopped were taken back",
					"jobs", result.Requeued, "abandoned", result.Abandoned)
			}
		}
	}
}

// reclaimUntilReady takes the jobs of the process that ran before this one
// back, and it asks the storage again while it does not answer.
//
// It answers with an error only when the context is done: the storage that is
// away for the moment the instance starts is a storage that comes back, and
// the instance waits for it rather than running no worker until an operator
// restarts it.
func (h *Host) reclaimUntilReady(ctx context.Context) error {
	wait := reclaimWaitMin

	for {
		err := h.reclaim(ctx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}

		h.logger.Warn("the jobs that a process left behind could not be taken back, trying again",
			"error", err, "wait", wait)

		if err := waitRetry(ctx, wait); err != nil {
			return err
		}

		wait *= 2
		if wait > reclaimWaitMax {
			wait = reclaimWaitMax
		}
	}
}

// reclaim puts the jobs of the workers that stopped back into their queues.
//
// The host reclaims before any worker of it takes a job, so the claims of its
// own workers are not among the ones it reads. Several hosts may run the
// queues of an instance at once: a claim carries a lease and a heartbeat that
// its worker refreshes, and the storage reclaims only a claim that has been
// quiet for StalledQuiet. The claims of a host that is still running are
// therefore left alone, and the ones that a stopped worker left behind are
// taken back.
func (h *Host) reclaim(ctx context.Context) error {
	reclaimer, ok := h.backend.(OrphanReclaimer)
	if !ok {
		return nil
	}

	var err error
	for attempt := 1; attempt <= reclaimAttempts; attempt++ {
		var result Reclaim
		result, err = reclaimer.ReclaimOrphans(ctx)
		if err == nil {
			if result.Requeued > 0 {
				h.logger.Warn("the jobs that a process left behind were taken back", "jobs", result.Requeued)
			}
			if result.Abandoned > 0 {
				h.logger.Error("the jobs that took the process with them more than the queue allows were given up",
					"jobs", result.Abandoned)
			}
			return nil
		}

		if attempt == reclaimAttempts {
			break
		}

		h.logger.Warn("the jobs that a process left behind could not be taken back, trying again",
			"attempt", attempt, "error", err)
		if err := waitRetry(ctx, reclaimRetryDelay); err != nil {
			return err
		}
	}

	return fmt.Errorf("queue: take back the jobs that a process left behind: %w", err)
}

// Stop carries out the jobs of the queues of the instance no more, and it
// waits for the workers to stop.
//
// The rules are the ones of the upstream QueueProcessorService.stop: the
// workers of all the queues are closed at once, and the jobs that they hold
// are written down before they stop.
//
// Source: packages/backend/src/queue/QueueProcessorService.ts
func (h *Host) Stop(ctx context.Context) error {
	if h == nil {
		return nil
	}

	if h.cancel != nil {
		h.cancel()
	}

	done := make(chan struct{})
	go func() {
		h.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
