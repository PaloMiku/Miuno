/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package note

import (
	"context"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// FederationChange is the mutation represented by a note's delivery.
type FederationChange string

const (
	FederationCreate FederationChange = "Create"
	FederationUpdate FederationChange = "Update"
	FederationDelete FederationChange = "Delete"
)

// Deliverer records an ActivityPub delivery using the note mutation's queries.
type Deliverer interface {
	RecordNoteDelivery(ctx context.Context, q *sqlc.Queries, n *sqlc.Note, change FederationChange) error
}

func (s *Service) recordDelivery(ctx context.Context, q *sqlc.Queries, n *sqlc.Note, change FederationChange) error {
	if s.deliverer == nil || n.LocalOnly || n.UserHost != nil {
		return nil
	}
	return s.deliverer.RecordNoteDelivery(ctx, q, n, change)
}
