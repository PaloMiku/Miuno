/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ErrUnrecoverable marks a failure that no further attempt may recover from.
//
// The upstream backend throws the error `Bull.UnrecoverableError` for it
// (packages/backend/src/queue/processors/DeliverProcessorService.ts), and the
// package BullMQ does not try such a job again.
var ErrUnrecoverable = errors.New("queue: the failure may not be recovered from")

// ErrLeaseLost means the job no longer belongs to this claim.
var ErrLeaseLost = errors.New("queue: the job lease was lost")

// ErrNotFound reports that there is no job with the given identifier.
var ErrNotFound = errors.New("queue: there is no such job")

// State is the state of a job of a queue.
//
// The names are the ones of the upstream BullMQ
// (packages/backend/src/core/QueueService.ts), which the upstream admin
// endpoints of the queues take as their parameter.
type State string

// The states of a job of a queue.
//
// The names are the ones of the upstream BullMQ, so that a client of the
// upstream backend may ask for a state the port knows.
const (
	// StateWaiting is the state of a job that waits for a worker.
	//
	// The upstream BullMQ counts the jobs of this state under the name
	// `waiting` (packages/backend/src/core/QueueService.ts).
	StateWaiting State = "waiting"

	// StateWait is the state of a job that waits for a worker, under the
	// name the upstream admin endpoints of the queues take.
	//
	// The upstream admin/queue/jobs endpoint takes the name `wait` for this
	// state, and the upstream BullMQ counts it under the name `waiting`
	// (packages/backend/src/server/api/endpoints/admin/queue/jobs.ts).
	StateWait State = "wait"

	// StateActive is the state of a job that a worker holds.
	StateActive State = "active"

	// StateDelayed is the state of a job that waits for its next attempt.
	StateDelayed State = "delayed"

	// StateCompleted is the state of a job that was carried out.
	StateCompleted State = "completed"

	// StateFailed is the state of a job that used up its attempts.
	//
	// It is the dead letter of the queue: the job stays in it, so that an
	// operator may look at it and try it again by hand.
	StateFailed State = "failed"
)

// StateByName returns the state of a job that goes by the given name.
//
// The rules are the ones of the upstream admin/queue/jobs endpoint: the name
// `wait` means the same state as the name `waiting` of the upstream BullMQ.
func StateByName(name string) (State, bool) {
	switch State(name) {
	case StateWaiting:
		return StateWaiting, true
	case StateWait:
		return StateWaiting, true
	case StateActive:
		return StateActive, true
	case StateDelayed:
		return StateDelayed, true
	case StateCompleted:
		return StateCompleted, true
	case StateFailed:
		return StateFailed, true
	}
	return "", false
}

// Job is a task of a queue.
//
// The fields are the ones of the upstream BullMQ job, as the upstream
// QueueService hands them to the client
// (packages/backend/src/core/QueueService.ts).
type Job struct {
	// Lease identifies this claim and is never exposed by the API.
	Lease string `json:"-"`

	// ID is the identifier of the job.
	//
	// The upstream backend holds the identifier in the key of the job, and
	// the client of the upstream backend sees it under this name.
	ID string `json:"id"`

	// Name is the name of the kind of the job.
	//
	// The upstream backend names the job of the delivery after the host it
	// delivers to
	// (packages/backend/src/core/QueueService.ts), and the names of the jobs
	// of the other queues after the kind of the work they do.
	Name string `json:"name"`

	// Data is the payload of the job.
	//
	// The upstream backend holds it as the JSON of the data of the job, and
	// the client of the upstream backend sees it under this name.
	Data json.RawMessage `json:"data"`

	// AttemptsMade is the number of the attempts that were made.
	//
	// The upstream backend hands it to the client under the name `attempts`
	// (packages/backend/src/core/QueueService.ts).
	AttemptsMade int `json:"attempts"`

	// MaxAttempts is the number of the attempts that may be made.
	//
	// The upstream backend holds it in the options of the job, and the
	// client of the upstream backend sees it there.
	MaxAttempts int `json:"maxAttempts"`

	// Timestamp is the moment the job was put into the queue.
	Timestamp int64 `json:"timestamp"`

	// ProcessedOn is the moment a worker took the job, or zero when no
	// worker took it.
	ProcessedOn int64 `json:"processedOn"`

	// FinishedOn is the moment the job was carried out or given up, or zero
	// when neither happened.
	FinishedOn int64 `json:"finishedOn"`

	// FailedReason is the reason the job was given up, or the empty string
	// when it was not given up.
	FailedReason string `json:"failedReason"`

	// ReturnValue is the answer of the worker that carried the job out.
	ReturnValue string `json:"returnValue"`

	// Progress is the percent of the work of the job that is done.
	Progress float64 `json:"progress"`

	// Delay is the wait of the job before it may be taken, in milliseconds.
	Delay int `json:"delay"`

	// Stacktrace holds the failures that the job recorded.
	Stacktrace []string `json:"stacktrace"`

	// State is the state the job is in.
	State State `json:"state"`
}

// Options are the choices of a caller that puts a job into a queue.
//
// The fields are the ones of the upstream BullMQ job options
// (packages/backend/src/core/QueueService.ts).
type Options struct {
	// Attempts is the number of the attempts that may be made.
	//
	// The upstream backend holds the number of the attempts of the delivery
	// in the setting `deliverJobMaxAttempts` and the number of the attempts
	// of the inbox in the setting `inboxJobMaxAttempts`
	// (packages/backend/src/core/QueueService.ts).
	Attempts int

	// Delay is the wait before the job may be taken.
	//
	// The upstream backend delays the jobs of the announcement archive until
	// the moment of the archive
	// (packages/backend/src/core/QueueService.ts).
	Delay time.Duration

	// JobID is the identifier the caller wants the job to have.
	//
	// The upstream backend names the job of the archive of an announcement
	// after the announcement and the moment of the archive, so that a second
	// job of the same archive does not come into being
	// (packages/backend/src/core/QueueService.ts).
	JobID string
}

// Counts are the numbers of the jobs of a queue in every state.
//
// The fields are the ones of the upstream BullMQ
// (packages/backend/src/core/QueueService.ts), which the upstream admin
// endpoints of the queues hand to the client.
type Counts struct {
	Waiting   int `json:"waiting"`
	Active    int `json:"active"`
	Delayed   int `json:"delayed"`
	Completed int `json:"completed"`
	Failed    int `json:"failed"`
}

// Metrics are the completed or failed jobs of a queue over a span of time.
//
// The fields are the ones of the upstream QueueMetrics
// (packages/frontend/src/pages/admin/job-queue.vue).
type Metrics struct {
	Meta  MetricsMeta `json:"meta"`
	Data  []int       `json:"data"`
	Count int         `json:"count"`
}

// MetricsMeta holds the totals of the metrics of a queue.
type MetricsMeta struct {
	Count     int   `json:"count"`
	PrevTS    int64 `json:"prevTS"`
	PrevCount int   `json:"prevCount"`
}

// DBInfo is the state of the storage of the queues.
//
// The fields are the ones of the db object of the upstream
// admin/queue/queue-stats endpoint.
type DBInfo struct {
	Version                  string
	Mode                     string
	RunID                    string
	ProcessID                string
	Port                     int
	OS                       string
	Uptime                   int64
	MemoryTotal              int64
	MemoryUsed               int64
	MemoryFragmentationRatio float64
	MemoryPeak               int64
	ClientsConnected         int
	ClientsBlocked           int
}

// MarshalData writes the work of a job as the JSON of it.
//
// The work of a job is the JSON that the worker of it reads. A caller that
// gives a structure has it written down as JSON, and a caller that gives JSON
// that is written down already has it taken as it is, so that the work of a
// job is never the JSON of a JSON.
//
// The rule matters because a worker that reads the work of a job into a
// structure fails when the work of the job is the JSON of a string.
func MarshalData(data any) ([]byte, error) {
	switch value := data.(type) {
	case nil:
		return []byte("null"), nil
	case []byte:
		return value, nil
	case json.RawMessage:
		return value, nil
	case string:
		// A caller that gives the JSON of the work of a job as a string has
		// written it down already, and it is taken as it is.
		return []byte(value), nil
	default:
		raw, err := json.Marshal(data)
		if err != nil {
			return nil, fmt.Errorf("queue: marshal the data of the job: %w", err)
		}
		return raw, nil
	}
}

// Backend is the storage of the jobs of the queues.
//
// The rules are the ones of the upstream BullMQ, which keeps its queues in
// Redis (packages/backend/src/queue/const.ts).
type Backend interface {
	// Add puts a job into a queue.
	//
	// The rules are the ones of the upstream BullMQ: the job waits for a
	// worker, unless it is to be delayed.
	Add(ctx context.Context, queue string, name string, data any, opts Options) (*Job, error)

	// Take takes the job that waits the longest out of a queue and hands it
	// to the caller, which holds it until it calls Done or Fail.
	//
	// It waits for a job until the context is done, and it reports that no
	// job came with an error of the context.
	Take(ctx context.Context, queue string) (*Job, error)

	// Done records that a job was carried out.
	//
	// The rules are the ones of the upstream BullMQ: the job stays in the
	// queue for a while, so that an operator may look at it.
	Done(ctx context.Context, queue string, job *Job, result string) error

	// Fail records that a job failed, and it either lets the job wait for
	// its next attempt or gives it up.
	//
	// The rules are the ones of the upstream BullMQ: a job that may be tried
	// again waits for the delay of the backoff, and a job that may not goes
	// into the dead letter of the queue.
	//
	// It reports whether the job is to be tried again.
	Fail(ctx context.Context, queue string, job *Job, reason string, unrecoverable bool) (retry bool, err error)

	// Counts returns the numbers of the jobs of a queue in every state.
	Counts(ctx context.Context, queue string) (Counts, error)

	// Jobs returns the jobs of a queue in the given states.
	//
	// The rules are the ones of the upstream BullMQ: the answer holds at
	// most the given number of jobs.
	Jobs(ctx context.Context, queue string, states []State, limit int) ([]*Job, error)

	// Job returns the job of a queue with the given identifier.
	//
	// It answers with a nil job when the job is gone, the way the upstream
	// BullMQ answers with an undefined one.
	Job(ctx context.Context, queue string, jobID string) (*Job, error)

	// Remove takes a job away.
	Remove(ctx context.Context, queue string, jobID string) error

	// Clear takes the jobs of a queue in the given states away.
	//
	// The empty list of the states takes every job away.
	Clear(ctx context.Context, queue string, states []State) error

	// PromoteJobs makes every job of the set of the delayed jobs of a queue
	// wait no longer.
	//
	// The rules are the ones of the upstream BullMQ (`Queue.promoteJobs`).
	PromoteJobs(ctx context.Context, queue string) error

	// Close closes the connection to the storage.
	Close() error
}

// Batch is one job of a list of jobs that go into one queue together.
type Batch struct {
	// Name is the name of the job.
	Name string
	// Data is the work of the job.
	Data any

	// DeduplicationKey identifies a durable handoff. Its receipt outlives
	// the retained job so a retry does not queue a completed delivery again.
	DeduplicationKey string
}

// BatchAdder is implemented by a queue that puts a list of jobs into one
// queue in one round trip to the storage.
//
// The deliveries of an activity go to one inbox each, and an activity that
// reaches a hundred inboxes would ask the storage a hundred times for the
// same work. A queue that implements this interface takes the list in one
// ask, and a caller that holds a list asks for it before it asks for the
// jobs one by one:
//
//	if batcher, ok := backend.(queue.BatchAdder); ok {
//		return batcher.AddMany(ctx, name, jobs, queue.Options{})
//	}
//
// A queue that does not implement it takes the jobs one by one, the way it
// always did.
type BatchAdder interface {
	// AddMany puts the jobs into the queue with the options of the call.
	//
	// The jobs share the options, and the identifier of each of them is
	// counted by the queue the way the identifier of one job is.
	AddMany(ctx context.Context, queue string, jobs []Batch, opts Options) error
}
