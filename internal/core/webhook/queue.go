/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package webhook

import (
	"context"
	"log/slog"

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

// Notify sends an event to the webhooks of an account.
//
// The rules are the ones of the upstream UserWebhookService.enqueueUserWebhook:
// only the webhooks that are used and that listen to the event get it.
//
// The upstream backend hands the request to a queue, so the caller never waits
// for it. The port does the same when the instance holds a queue, and it
// sends the requests right away when it holds none, and a webhook that fails
// does not stop the others.
func (s *Service) Notify(ctx context.Context, userID, eventType string, content map[string]any) error {
	hooks, err := s.List(ctx, userID)
	if err != nil {
		return err
	}

	backend := s.currentQueue()

	for i := range hooks {
		hook := &hooks[i]
		if !hook.Active || !listens(hook.On, eventType) {
			continue
		}

		if backend != nil {
			if err := s.enqueue(ctx, backend, hook, eventType, content); err != nil {
				// The other hooks still hear of the event, and the event the
				// hook lost is gone for good, so the loss is a notice in the
				// log rather than a silence.
				slog.Default().Warn("a webhook was not told of its event", "webhookId", hook.ID, "event", eventType, "error", err)
				continue
			}
			continue
		}

		if err := s.Deliver(ctx, hook, eventType, content); err != nil {
			slog.Default().Warn("a webhook was not told of its event", "webhookId", hook.ID, "event", eventType, "error", err)
			continue
		}
	}

	return nil
}
