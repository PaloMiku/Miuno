/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package schedulqueue carries out the jobs of the instance that publish the
// notes that were written to be published later.
//
// The upstream backend puts the publication of a scheduled note into the
// queue of the scheduled notes, and it delays it until the moment that the
// note was scheduled for. The port puts it into the same queue, and it
// delays it the same way.
//
// The rules are the ones of the upstream PostScheduledNoteProcessorService
// (packages/backend/src/queue/processors/PostScheduledNoteProcessorService.ts).
package schedulqueue

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// QueuePostScheduledNote is the name of the queue of the scheduled notes.
//
// The name is the name of the upstream backend, so that the queue of the two
// of them may be read by the same tools.
const QueuePostScheduledNote = "postScheduledNote"

// jobData is the work of the job of the publication of a scheduled note.
//
// The rules are the ones of the upstream PostScheduledNoteJobData.
type jobData struct {
	// NoteDraftID is the identifier of the draft of the note.
	NoteDraftID string `json:"noteDraftId"`
}

// Processor carries out the jobs of the queue of the scheduled notes.
type Processor struct {
	// Pool is the pool of the database of the instance.
	Pool *db.Pool

	// Queries are the queries of the compiler of the queries.
	Queries *sqlc.Queries

	// Config is the configuration of the instance.
	Config *config.Config

	// Publish publishes the note of the draft.
	//
	// The upstream backend publishes it with the service of the creation of
	// the notes of it, and the port takes the publishing from the outside,
	// so that the package of the queues does not have to know the package of
	// the notes.
	Publish func(ctx context.Context, draftID string) error
}

// Handle carries out one job of the queue of the scheduled notes.
//
// The rules are the ones of the upstream worker of that queue.
func (p *Processor) Handle(ctx context.Context, job *queue.Job) (string, error) {
	var data jobData
	if err := json.Unmarshal(job.Data, &data); err != nil {
		return "", fmt.Errorf("schedulqueue: read the work of the job: %w", err)
	}
	if data.NoteDraftID == "" {
		return "", fmt.Errorf("schedulqueue: the job names no draft")
	}

	if p.Publish == nil {
		return "", fmt.Errorf("schedulqueue: the publishing of the note is not set")
	}

	if err := p.Publish(ctx, data.NoteDraftID); err != nil {
		return "", fmt.Errorf("schedulqueue: publish the note: %w", err)
	}
	return "ok", nil
}

// Enqueue puts the publication of a scheduled note into the queue of the
// scheduled notes.
//
// The rules are the ones of the upstream NoteDraftService.schedule: the
// publication waits in the queue of it until the moment that the note was
// scheduled for.
func Enqueue(ctx context.Context, backend queue.Backend, draftID string, scheduledAt time.Time) error {
	if backend == nil {
		return nil
	}

	delay := time.Until(scheduledAt)
	if delay < 0 {
		// The moment of the publication has passed, so the note is
		// published at once.
		delay = 0
	}

	if _, err := backend.Add(ctx, QueuePostScheduledNote, draftID, jobData{NoteDraftID: draftID}, queue.Options{Delay: delay}); err != nil {
		return fmt.Errorf("schedulqueue: put the publication into the queue: %w", err)
	}
	return nil
}

// Clear takes the publication of a scheduled note out of the queue.
//
// The rules are the ones of the upstream NoteDraftService.clearSchedule: the
// job of the draft is taken away, so that a draft that was changed or that
// was deleted waits for no publication.
//
// The jobs of the queue are read and looked at one by one, the way the
// upstream backend does it, and the name of a job is the identifier of the
// draft it publishes.
func Clear(ctx context.Context, backend queue.Backend, draftID string) error {
	if backend == nil {
		return nil
	}

	jobs, err := backend.Jobs(ctx, QueuePostScheduledNote, []queue.State{
		queue.StateDelayed,
		queue.StateWaiting,
		queue.StateActive,
	}, clearLimit)
	if err != nil {
		return fmt.Errorf("schedulqueue: read the jobs of the queue: %w", err)
	}

	for _, job := range jobs {
		if job == nil || job.Name != draftID {
			continue
		}
		if err := backend.Remove(ctx, QueuePostScheduledNote, job.ID); err != nil {
			return fmt.Errorf("schedulqueue: take the publication of the draft away: %w", err)
		}
	}
	return nil
}

// clearLimit is the number of the jobs of the queue that are read when the
// publication of a draft is taken away.
const clearLimit = 1000
