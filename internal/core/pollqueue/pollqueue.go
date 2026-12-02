/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package pollqueue carries out the jobs of the instance that tell the
// accounts of it that the poll of a note is over.
//
// The upstream backend puts the notification of the end of a poll into the
// queue of the notifications of the ended polls, and it delays it until the
// moment that the poll ends. The port puts it into the same queue, and it
// delays it the same way.
//
// The rules are the ones of the upstream EndedPollNotificationProcessorService
// (packages/backend/src/queue/processors/EndedPollNotificationProcessorService.ts).
package pollqueue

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

// QueueEndedPollNotification is the name of the queue of the notifications
// of the ended polls.
//
// The name is the name of the upstream backend, so that the queue of the two
// of them may be read by the same tools.
const QueueEndedPollNotification = "endedPollNotification"

// jobData is the work of the job of the notification of the end of a poll.
//
// The rules are the ones of the upstream EndedPollNotificationJobData.
type jobData struct {
	// NoteID is the identifier of the note that holds the poll.
	NoteID string `json:"noteId"`
}

// Processor carries out the jobs of the queue of the notifications of the
// ended polls.
type Processor struct {
	// Pool is the pool of the database of the instance.
	Pool *db.Pool

	// Queries are the queries of the compiler of the queries.
	Queries *sqlc.Queries

	// Config is the configuration of the instance.
	Config *config.Config

	// Notify tells the accounts that voted for the poll of the note that it
	// is over.
	//
	// The upstream backend tells them with the service of the
	// notifications of it, and the port takes the telling from the outside,
	// so that the package of the queues does not have to know the package
	// of the notifications.
	Notify func(ctx context.Context, noteID string) error
}

// Handle carries out one job of the queue of the notifications of the ended
// polls.
//
// The rules are the ones of the upstream worker of that queue.
func (p *Processor) Handle(ctx context.Context, job *queue.Job) (string, error) {
	var data jobData
	if err := json.Unmarshal(job.Data, &data); err != nil {
		return "", fmt.Errorf("pollqueue: read the work of the job: %w", err)
	}
	if data.NoteID == "" {
		return "", fmt.Errorf("pollqueue: the job names no note")
	}

	if p.Notify == nil {
		return "", fmt.Errorf("pollqueue: the telling of the accounts is not set")
	}

	if err := p.Notify(ctx, data.NoteID); err != nil {
		return "", fmt.Errorf("pollqueue: tell the accounts of the poll: %w", err)
	}
	return "ok", nil
}

// Enqueue puts the notification of the end of the poll of a note into the
// queue of the notifications of the ended polls.
//
// The rules are the ones of the upstream NoteCreateService: the notification
// waits in the queue of it until the moment that the poll ends.
func Enqueue(ctx context.Context, backend queue.Backend, noteID string, expiresAt time.Time) error {
	if backend == nil {
		return nil
	}

	delay := time.Until(expiresAt)
	if delay < 0 {
		// The poll is already over, so the notification goes at once.
		delay = 0
	}

	if _, err := backend.Add(ctx, QueueEndedPollNotification, noteID, jobData{NoteID: noteID}, queue.Options{Delay: delay}); err != nil {
		return fmt.Errorf("pollqueue: put the notification into the queue: %w", err)
	}
	return nil
}
