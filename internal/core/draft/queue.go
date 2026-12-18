/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package draft

import (
	"context"
	"log/slog"
	"time"

	"github.com/PaloMiku/miuno/internal/core/queue"
)

// The queue the package puts its work into.
//
// The upstream backend holds the queues of the instance in the service
// `QueueService`, and every part of the backend that puts work into a queue
// asks it for the queue. The port keeps one queue, the one the composition
// root handed over at the start up, because an instance serves one database
// and the queue of the process that serves it.
//
// currentQueue returns the queue of the work of the service.
//
// It answers with nothing when the service was built without one, and the
// service runs no job of its own then.
func (s *Service) currentQueue() queue.Backend {
	return s.queue
}

// The batch and the interval of the worker of the scheduled drafts of an
// instance that runs no queue of the jobs.
const (
	dueScheduledBatchSize = 100
	dueScheduledInterval  = 15 * time.Second
)

// RunDueWorker publishes the scheduled drafts whose moment has come until
// the context is done.
//
// The upstream backend keeps the delayed jobs of the scheduled notes in the
// queue of the instance, and an instance that runs no queue has no worker of
// it. The worker reads the drafts that are due out of the database instead,
// so that a scheduled note is published in the standalone mode as well and
// the drafts that were written by a migration are not left behind.
//
// The worker answers at once when the instance holds a queue, because the
// worker of the queue publishes the notes then.
func (s *Service) RunDueWorker(ctx context.Context, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}
	if s.currentQueue() != nil {
		return nil
	}

	publish := func() {
		for {
			if ctx.Err() != nil {
				return
			}

			rows, err := s.queries.NoteDraftDueScheduled(ctx, dueScheduledBatchSize)
			if err != nil {
				if ctx.Err() == nil {
					logger.Error("read the scheduled drafts that are due", "error", err)
				}
				return
			}
			if len(rows) == 0 {
				return
			}

			for i := range rows {
				if ctx.Err() != nil {
					return
				}
				if err := s.Publish(ctx, rows[i].ID); err != nil {
					if ctx.Err() == nil {
						logger.Error("publish the note of a scheduled draft",
							"draft_id", rows[i].ID,
							"error", err,
						)
					}
					return
				}
			}

			if len(rows) < dueScheduledBatchSize {
				return
			}
		}
	}

	publish()

	ticker := time.NewTicker(dueScheduledInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			publish()
		}
	}
}
