/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package note

import (
	"github.com/PaloMiku/miuno/internal/core/queue"
)

// The queue the notes of the instance put their work into.
//
// The upstream backend holds the queues of the instance in the service
// `QueueService`, and every part of the backend that puts work into a queue
// asks it for the queue. The port keeps one queue, the one the composition
// root handed over at the start up, because an instance serves one database
// and the queue of the process that serves it.
// //
// currentQueue returns the queue of the work of the notes.
//
// It answers with nothing when the service was built without one, and the
// notes run no job of their own then.
func (s *Service) currentQueue() queue.Backend {
	return s.queue
}
