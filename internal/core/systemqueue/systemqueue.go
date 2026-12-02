/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package systemqueue carries out the jobs of the instance that run at the
// moments of the day that the upstream backend names them at.
//
// The upstream backend puts the jobs of the system into the queue of the
// system, and it puts them there again at the moments of the day that the
// patterns of them name. The port puts them into the same queue, and it puts
// them there at the same moments.
//
// The rules are the ones of the upstream REPEATABLE_SYSTEM_JOB_DEF of the
// service `QueueService` (packages/backend/src/core/QueueService.ts).
package systemqueue

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/PaloMiku/miuno/internal/core/queue"
)

// The jobs of the queue of the system and the moments of the day that they
// run at.
//
// The rules are the ones of the upstream REPEATABLE_SYSTEM_JOB_DEF: the charts
// are ticked at the fifty-fifth minute of every hour, the charts of the days
// that are over and the rows of the instance that are over are taken away at
// the middle of the night, the mutings that ran out of time are looked at
// every five minutes, and the notes of the other instances are taken away at
// four in the morning, which is the hour that the fewest people are awake in.
var jobs = []struct {
	// Name is the name of the job.
	Name string
	// Pattern is the moment of the day the job runs at, in the five fields
	// of a cron pattern: minute, hour, day of the month, month and day of
	// the week.
	//
	// The patterns are the ones of the upstream backend, and the job runs at
	// the first moment that matches one, never at the moment the scheduler
	// starts.
	Pattern string
}{
	{Name: "tickCharts", Pattern: "55 * * * *"},
	{Name: "aggregateRetention", Pattern: "0 0 * * *"},
	{Name: "clean", Pattern: "0 0 * * *"},
	{Name: "cleanRemoteNotes", Pattern: "0 4 * * *"},
	{Name: "checkExpiredMutings", Pattern: "*/5 * * * *"},
	{Name: "bakeBufferedReactions", Pattern: "0 0 * * *"},
	{Name: "checkModeratorsActivity", Pattern: "30 * * * *"},
	{Name: "resyncCharts", Pattern: "0 0 * * *"},
	{Name: "cleanCharts", Pattern: "0 0 * * *"},
	// The port reads the documents of the accounts of the other instances
	// again only when something of the instance asks for the account, so an
	// account that nothing names is never read again. The walk reads the
	// ones that are a day old on its own, at the hour of the cleaning of the
	// notes, when the fewest people are awake in.
	{Name: "refreshRemoteUsers", Pattern: "10 4 * * *"},
}

// Names returns the names of the jobs of the queue of the system.
//
// The names are the names of the upstream backend, so that a caller of the
// upstream backend may ask for a job that the port does not have.
func Names() []string {
	out := make([]string, 0, len(jobs))
	for _, job := range jobs {
		out = append(out, job.Name)
	}
	return out
}

// Scheduler puts the jobs of the system into the queue of the system at the
// moments of the day that they run at.
//
// The upstream backend holds the repeating jobs of the system in the service
// `QueueService`, and it adds them to the queue of the system when the
// service starts and every time that they run.
type Scheduler struct {
	// backend holds the jobs of the queues of the instance.
	backend queue.Backend
}

// NewScheduler returns a scheduler that puts the jobs of the system into
// the given backend.
func NewScheduler(backend queue.Backend) *Scheduler {
	return &Scheduler{backend: backend}
}

// Run puts the jobs of the system into the queue of the system until the
// context is done.
//
// The upstream backend registers the repeating jobs of the system with their
// cron patterns and with `immediately: false`, so a job waits for the first
// moment that matches its pattern rather than running when the instance
// starts. The port does the same, and the jobs of the system wait in the queue
// of it for the worker of that queue.
func (s *Scheduler) Run(ctx context.Context) error {
	if s.backend == nil {
		// The instance holds no queue, so there is nothing to put the jobs
		// of the system into.
		<-ctx.Done()
		return ctx.Err()
	}

	// A pattern that nothing matches is a mistake of the port rather than a
	// state of the instance, so it stops the scheduler before any job waits.
	for _, job := range jobs {
		if _, err := nextRun(job.Pattern, time.Now()); err != nil {
			return fmt.Errorf("systemqueue: the pattern of the job %q: %w", job.Name, err)
		}
	}

	for _, job := range jobs {
		go func(name, pattern string) {
			for {
				next, err := nextRun(pattern, time.Now())
				if err != nil {
					slog.Default().Error("the scheduler of the jobs of the system gave up a job",
						"job", name, "pattern", pattern, "error", err)
					return
				}

				timer := time.NewTimer(time.Until(next))
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}

				s.enqueue(ctx, name, next)
			}
		}(job.Name, job.Pattern)
	}

	<-ctx.Done()
	return ctx.Err()
}

// enqueue puts one job of the system into the queue of the system.
//
// The rules are the ones of the upstream repeatable jobs of the system: they
// are added to the queue of it with the name of the job and with no work of
// their own, because the work of them is the work of the job.
//
// The identifier of the job is the moment of it rather than a counter, so that
// every process of the instance that runs the scheduler puts one job into the
// queue for the same moment rather than one job each: the queue takes the
// second job of an identifier it holds as the job that is there.
//
// Source: packages/backend/src/queue/QueueProcessorService.ts
func (s *Scheduler) enqueue(ctx context.Context, name string, moment time.Time) {
	jobID := name + ":" + moment.UTC().Format("20060102T1504")
	if _, err := s.backend.Add(ctx, "system", name, map[string]any{}, queue.Options{JobID: jobID}); err != nil {
		// The instance may be restarting, or the Redis may be out of reach
		// for a moment. The scheduler tries again at the next moment of the
		// job, so the loss of this one is a notice in the log rather than
		// an error the instance cannot answer.
		slog.Default().Warn("a job of the system was not put into the queue", "job", name, "moment", jobID, "error", err)
		return
	}
}

// Handler carries out the jobs of the queue of the system.
//
// The upstream backend has a processor for every job of the system, and the
// port carries out the jobs that it knows and refuses the ones that it does
// not know, the way the workers of the other queues do.
type Handler struct {
	// Run carries out the job with the given name.
	Run func(ctx context.Context, name string) error
}

// Handle carries out one job of the queue of the system.
//
// The upstream backend has a processor for every job of the system, and the
// port carries out the jobs that it knows and refuses the ones that it does
// not know, the way the workers of the other queues do.
func (h *Handler) Handle(ctx context.Context, job *queue.Job) (string, error) {
	if h == nil || h.Run == nil {
		return "", fmt.Errorf("systemqueue: the work of the job %q is not set", job.Name)
	}

	known := false
	for _, name := range Names() {
		if name == job.Name {
			known = true
			break
		}
	}
	if !known {
		return "", fmt.Errorf("systemqueue: the job %q is not one of the jobs of the system", job.Name)
	}

	if err := h.Run(ctx, job.Name); err != nil {
		return "", fmt.Errorf("systemqueue: carry out the job %q: %w", job.Name, err)
	}
	return "ok", nil
}

// EnqueueForTest puts one job of the system into the queue at the given
// moment.
//
// The test of the identifier of the job uses it, because the scheduler waits
// for the moments of the day and a test may not wait for one. The command of
// the instance never calls it.
func EnqueueForTest(s *Scheduler, ctx context.Context, name string, moment time.Time) {
	s.enqueue(ctx, name, moment)
}
