/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package objectstoragequeue quarantines legacy object storage jobs that lack
// the physical namespace needed for safe deletion.
package objectstoragequeue

import (
	"context"
	"fmt"

	"github.com/PaloMiku/miuno/internal/core/queue"
)

const (
	QueueObjectStorage = "objectStorage"
	JobDeleteFile      = "deleteFile"
)

// Handle keeps the job and its failure in the queue's failed state for review.
func Handle(_ context.Context, job *queue.Job) (string, error) {
	if job.Name != JobDeleteFile {
		return "", fmt.Errorf("unsupported object storage job: %w", queue.ErrUnrecoverable)
	}
	return "", fmt.Errorf("legacy object storage deletion lacks a verified backend identity: %w", queue.ErrUnrecoverable)
}
