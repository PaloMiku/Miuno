/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"context"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// Deliverer tells the followers of an account that something of the account
// changed.
//
// The upstream backend renders the activities with the service
// `ApRendererService` and delivers them with the service
// `ApDeliverManagerService`. The port takes the deliverer from the outside, so
// that the package of the accounts does not have to know of the queue of the
// delivery.
//
// Source: packages/backend/src/core/NotePiningService.ts
type Deliverer interface {
	// DeliverPinnedChange tells the followers of the account that a note of it
	// was pinned, or taken out of the featured notes of it.
	//
	// Source: packages/backend/src/core/NotePiningService.ts:114
	DeliverPinnedChange(ctx context.Context, me *sqlc.User, note *sqlc.Note, added bool) error

	// DeliverAccountUpdate tells the followers of the account that the
	// document of it changed.
	//
	// Source: packages/backend/src/core/AccountUpdateService.ts:30
	DeliverAccountUpdate(ctx context.Context, me *sqlc.User) error
}

// currentDeliverer returns the deliverer of the service.
//
// It answers with nothing when the service was built without one, and the
// delivery of the instance is off then.
func (s *Service) currentDeliverer() Deliverer {
	return s.deliverer
}
