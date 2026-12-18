/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package queue holds the work of the instance and answers the questions
// about the queues of the instance.
//
// The upstream backend holds the work of the instance in the queues of BullMQ,
// which run in Redis. The port keeps the work of the instance in the queues of
// a backend as well, so that a job that is put into a queue waits for a
// worker, and so that a job that fails waits for its next attempt.
//
// The rules are the ones of the upstream QueueService
// (packages/backend/src/core/QueueService.ts).
package queue

import (
	"context"
	"log/slog"
	"time"
)

// Types lists the kinds of the queues of the upstream backend.
//
// The list is the one of the upstream backend, so that a client of the
// upstream backend may ask for a queue that the port does not have.
var Types = []string{
	"system",
	"endedPollNotification",
	"postScheduledNote",
	"deliver",
	"inbox",
	"db",
	"relationship",
	"objectStorage",
	"userWebhookDeliver",
	"systemWebhookDeliver",
}

// IsType reports whether the name is the name of a kind of the queues of the
// upstream backend.
func IsType(name string) bool {
	for _, candidate := range Types {
		if candidate == name {
			return true
		}
	}
	return false
}

// OrphanReclaimer takes the jobs that a process left behind back into their
// queues.
//
// A backend implements it when the job of a process that stopped without
// finishing it stays behind: a process that is killed while it carries out a
// job leaves the job in the state of the running jobs, and no other process
// takes it again.
//
// The rules are the ones of the upstream BullMQ, which writes the job of a
// stalled worker back into the waiting list once the time of the lock of the
// worker is out (packages/backend/src/queue/QueueProcessorService.ts).
type OrphanReclaimer interface {
	// ReclaimOrphans puts the jobs that a process left behind back into
	// their queues, and it answers with what it did with them.
	ReclaimOrphans(ctx context.Context) (Reclaim, error)
}

// Reclaim is what a reclaim of the jobs of a stopped process made of them.
type Reclaim struct {
	// Requeued is the number of the jobs that wait in their queues again.
	Requeued int

	// Abandoned is the number of the jobs that were given up, because more
	// of their workers stopped than the queue allows.
	//
	// A job that keeps taking the process with it is a job that is tried
	// again on every start of the instance, and an instance that restarts
	// for other reasons would try it forever.
	Abandoned int
}

// MaxStalledCount is the number of the times a job may be taken back from a
// worker that stopped before the job is given up.
//
// The rules are the ones of the upstream BullMQ, whose `maxStalledCount` is
// one unless the instance names another number
// (packages/backend/src/queue/QueueProcessorService.ts).
const MaxStalledCount = 1

// StalledReclaimer takes the jobs of the workers that stopped saying that they
// are alive back into their queues.
//
// A backend implements it when a job whose worker stopped in the middle of it
// stays in the state of the running jobs while the process runs: the reclaim
// of the start of the instance takes such a job back, and the process that
// runs for weeks never starts again, so the job waits for as long as the
// process runs.
//
// The rules are the ones of the upstream BullMQ, whose check of the stalled
// jobs runs beside the workers and takes a job back once the lock of its
// worker is out (packages/backend/src/queue/QueueProcessorService.ts).
type StalledReclaimer interface {
	// ReclaimStalled takes the jobs whose worker said nothing for the given
	// time back into their queues, and it answers with what it did with
	// them.
	ReclaimStalled(ctx context.Context, quietFor time.Duration) (Reclaim, error)
}

// LeaseKeeper is implemented by a backend whose jobs carry the moment their
// worker last said that it is alive.
//
// A worker that carries a job out for longer than the time of the quiet of a
// stalled job tells the storage that it is still there, so that the reclaim
// of the stalled jobs does not take the job out of its hands.
type LeaseKeeper interface {
	// KeepLease records that the worker of the job is still carrying it out.
	KeepLease(ctx context.Context, queue string, job *Job) error
}

// TickActivity reports the jobs of a queue that became active since the
// previous call.
//
// The upstream backend counts the events of the queue of BullMQ, and the
// measures of the queues tell how many jobs were processed between two ticks.
// A backend counts the jobs it hands to its workers for that.
type TickActivity interface {
	// ActiveSincePrevTick returns the number of the jobs of the queue that
	// were taken since the previous call, and it resets the count.
	ActiveSincePrevTick(name string) int
}

// Pauser stops a queue from handing its jobs out and starts it again.
//
// A backend implements it when the taking of the jobs goes through it: a
// queue that is paused keeps its jobs in the waiting list, and the worker
// that asks for one is made to wait, the way the upstream BullMQ pauses a
// queue (`Queue.pause`, which moves nothing — the jobs stay where they are
// and the workers are told to stand down).
type Pauser interface {
	// Pause stops the queue from handing its jobs out.
	Pause(ctx context.Context, queue string) error

	// Resume starts the queue again.
	Resume(ctx context.Context, queue string) error

	// IsPaused reports whether the queue is stopped.
	IsPaused(ctx context.Context, queue string) (bool, error)
}

// DeadLetterRequeuer puts one job of the dead letter of a queue back into the
// waiting list of it.
//
// A backend implements it when the jobs that used up their attempts stay in
// the queue, which is what a dead letter is for: an operator who reads the
// failure of a job and wants it carried out again asks the backend that holds
// it to put it back, and a backend that holds no dead letter has nothing to
// put back.
//
// The rules are the ones of the upstream BullMQ, whose `Job.retry` moves a
// job of the failed set back to the waiting list
// (packages/backend/src/queue/QueueProcessorService.ts).
type DeadLetterRequeuer interface {
	// RequeueFailed puts the job of the given identifier back into its queue.
	//
	// It reports that there is no such job in the dead letter with the error
	// ErrNotFound.
	RequeueFailed(ctx context.Context, queue string, jobID string) error
}

// Service answers the questions about the queues of the instance.
//
// The service holds a backend when one was given to it, and it answers with
// the state of the queues of the backend then. A service without a backend
// answers with empty values, because the instance runs no work in its
// process.
type Service struct {
	backend Backend
	ctx     context.Context
}

// New returns a service that answers about the queues of the instance.
//
// The service holds no backend, so it answers with empty values.
func New() *Service {
	return &Service{
		ctx: context.Background(),
	}
}

// NewWithBackend returns a service that answers about the queues of the
// instance, and that reads them from the given backend.
//
// The context is the one of the calls of the backend.
func NewWithBackend(ctx context.Context, backend Backend) *Service {
	return &Service{
		backend: backend,
		ctx:     ctx,
	}
}

// Counts returns the number of the jobs of a queue in every state.
//
// The rules are the ones of the upstream QueueService: a queue that has no job
// holds none of them.
func (s *Service) Counts() map[string]any {
	return map[string]any{
		"waiting":   0,
		"active":    0,
		"completed": 0,
		"failed":    0,
		"delayed":   0,
	}
}

// countsOf returns the number of the jobs of a queue in every state, as the
// backend holds them.
//
// It answers with empty values when the instance holds no backend, or when
// the backend does not answer.
func (s *Service) countsOf(name string) map[string]any {
	if s.backend == nil {
		return s.Counts()
	}

	counts, err := s.backend.Counts(s.ctx, name)
	if err != nil {
		return s.Counts()
	}

	return map[string]any{
		"waiting":   counts.Waiting,
		"active":    counts.Active,
		"completed": counts.Completed,
		"failed":    counts.Failed,
		"delayed":   counts.Delayed,
	}
}

// Metrics returns the measures of a queue over a span of time.
//
// The rules are the ones of the upstream QueueService: a queue that has no job
// holds no measure.
func (s *Service) Metrics() map[string]any {
	return map[string]any{
		"meta": map[string]any{
			"count":     0,
			"prevTS":    0,
			"prevCount": 0,
		},
		"data":  []any{},
		"count": 0,
	}
}

// Queues returns the queues of the instance.
//
// The rules are the ones of the upstream QueueService.queueGetQueues: every
// kind of the queues of the upstream backend is a queue of the instance, and
// the state of the pause of a queue is the one its backend holds.
func (s *Service) Queues() []any {
	out := []any{}
	for _, name := range Types {
		out = append(out, map[string]any{
			"name":     name,
			"counts":   s.countsOf(name),
			"isPaused": s.pausedOf(name),
			"metrics": map[string]any{
				"completed": s.Metrics(),
				"failed":    s.Metrics(),
			},
		})
	}
	return out
}

// pausedOf asks the backend whether the queue is stopped, and it answers that
// it is not when the instance holds no backend that can say so.
func (s *Service) pausedOf(name string) bool {
	pauser, ok := s.backend.(Pauser)
	if !ok {
		return false
	}
	paused, err := pauser.IsPaused(s.ctx, name)
	if err != nil {
		return false
	}
	return paused
}

// Queue returns the queue with the given name.
//
// The rules are the ones of the upstream QueueService.queueGetQueue. The
// upstream backend tells the state of the database of the queues, and the port
// has no such database, so the port answers with empty values.
func (s *Service) Queue(name string) map[string]any {
	return map[string]any{
		"name":          name,
		"qualifiedName": "bull:" + name,
		"counts":        s.countsOf(name),
		"isPaused":      false,
		"metrics": map[string]any{
			"completed": s.Metrics(),
			"failed":    s.Metrics(),
		},
		"db": map[string]any{
			"version":   "",
			"mode":      "standalone",
			"runId":     "",
			"processId": "",
			"port":      0,
			"os":        "",
			"uptime":    0,
			"memory": map[string]any{
				"total":              0,
				"used":               0,
				"fragmentationRatio": 0,
				"peak":               0,
			},
			"clients": map[string]any{
				"blocked":   0,
				"connected": 0,
			},
		},
	}
}

// Stats returns the number of the jobs of the queues that the upstream backend
// counts.
//
// The rules are the ones of the upstream admin/queue/stats endpoint.
func (s *Service) Stats() map[string]any {
	return map[string]any{
		"deliver":       s.countsOf("deliver"),
		"inbox":         s.countsOf("inbox"),
		"db":            s.countsOf("db"),
		"objectStorage": s.countsOf("objectStorage"),
	}
}

// JobsInStates returns the jobs of the queue with the given name that are in
// the given states.
//
// The rules are the ones of the upstream QueueService.queueGetJobs: the
// answer holds at most a hundred jobs.
func (s *Service) JobsInStates(name string, states []State) []any {
	return s.jobsOf(name, states)
}

// Job returns the job of the queue with the given name that has the given
// identifier.
//
// The rules are the ones of the upstream QueueService.queueGetJob: a job that
// is gone is answered with nothing, and a job that is there is answered with
// the name of it, its data, the number of the attempts that were made, and
// the reason it was given up.
func (s *Service) Job(name, jobID string) (map[string]any, bool) {
	if s.backend == nil {
		return nil, false
	}

	job, err := s.backend.Job(s.ctx, name, jobID)
	if err != nil {
		slog.Default().Warn("the job of the queue was not read", "queue", name, "job", jobID, "error", err)
		return nil, false
	}
	if job == nil {
		return nil, false
	}

	return s.packJob(job), true
}

// jobsOf returns the jobs of a queue that are in the given states.
//
// The empty list of the states asks for the jobs of every state.
func (s *Service) jobsOf(name string, states []State) []any {
	if s.backend == nil {
		return []any{}
	}

	if len(states) == 0 {
		states = []State{
			StateWaiting,
			StateActive,
			StateDelayed,
			StateCompleted,
			StateFailed,
		}
	}

	jobs, err := s.backend.Jobs(s.ctx, name, states, 100)
	if err != nil {
		return []any{}
	}

	out := make([]any, 0, len(jobs))
	for _, job := range jobs {
		out = append(out, s.packJob(job))
	}
	return out
}

// packJob renders a job as the upstream QueueService renders it.
//
// The rules are the ones of the upstream packJobData
// (packages/backend/src/core/QueueService.ts): the client of the upstream
// backend sees the name of the job, its data, the number of the attempts that
// were made, and the reason it was given up.
func (s *Service) packJob(job *Job) map[string]any {
	return map[string]any{
		"id":           job.ID,
		"name":         job.Name,
		"data":         job.Data,
		"opts":         map[string]any{"attempts": job.MaxAttempts},
		"timestamp":    job.Timestamp,
		"processedOn":  job.ProcessedOn,
		"processedBy":  "",
		"finishedOn":   job.FinishedOn,
		"progress":     0,
		"attempts":     job.AttemptsMade,
		"delay":        0,
		"failedReason": job.FailedReason,
		"stacktrace":   []string{},
		"returnValue":  job.ReturnValue,
		"isFailed":     job.FailedReason != "",
	}
}

// JobLogs returns the log of the job with the given identifier.
//
// The rules are the ones of the upstream QueueService.queueGetJobLogs.
func (s *Service) JobLogs(_, _ string) []string {
	return []string{}
}

// Clear takes the jobs of a queue in the given state away.
//
// The rules are the ones of the upstream QueueService.queueClear: the state
// of all of them (`*`) takes the jobs of every state away.
func (s *Service) Clear(name, state string) error {
	if s.backend == nil {
		return nil
	}
	return s.backend.Clear(s.ctx, name, clearStates(state))
}

// PromoteJobs makes the jobs of a queue wait no longer.
//
// The rules are the ones of the upstream QueueService.queuePromoteJobs
// (`Queue.promoteJobs`): every job of the set of the delayed jobs goes into
// the waiting list, whatever moment it waits for.
func (s *Service) PromoteJobs(name string) error {
	if s.backend == nil {
		return nil
	}
	return s.backend.PromoteJobs(s.ctx, name)
}

// Pause stops a queue from handing its jobs out.
//
// The rules are the ones of the upstream QueueService.queuePause.
func (s *Service) Pause(name string) error {
	pauser, ok := s.backend.(Pauser)
	if !ok {
		return nil
	}
	return pauser.Pause(s.ctx, name)
}

// Resume starts a queue again.
//
// The rules are the ones of the upstream QueueService.queueResume.
func (s *Service) Resume(name string) error {
	pauser, ok := s.backend.(Pauser)
	if !ok {
		return nil
	}
	return pauser.Resume(s.ctx, name)
}

// clearStates renders the state of the clear call as the list of the states
// the backend takes away. The state of all of them is the list of every
// state, the way the upstream backend cleans one state per call.
func clearStates(state string) []State {
	switch state {
	case "*", "":
		return []State{StateWaiting, StateActive, StateDelayed, StateCompleted, StateFailed}
	case "wait":
		return []State{StateWaiting}
	case "active":
		return []State{StateActive}
	case "delayed":
		return []State{StateDelayed}
	case "completed":
		return []State{StateCompleted}
	case "failed":
		return []State{StateFailed}
	}
	// The states the port does not hold (paused, prioritized) hold no job.
	return nil
}
