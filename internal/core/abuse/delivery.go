/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package abuse

import (
	"context"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// Deliverer sends a report of the abuse to the instance of the reported
// account.
//
// The upstream backend renders the report with the service `ApRendererService`
// and puts it into the queue of the delivery with the service `QueueService`.
// The port takes the deliverer from the outside, so that the package of the
// reports does not have to know of the renderer nor of the queue.
//
// Source: packages/backend/src/core/AbuseReportService.ts:137
type Deliverer interface {
	// DeliverReport sends the report to the inbox of the reported account.
	//
	// The activity is the report of the abuse, and the account of the actor
	// of the instance signs it, so that the moderator who forwarded the
	// report stays hidden from the other instance.
	//
	// Source: packages/backend/src/core/AbuseReportService.ts:143
	DeliverReport(ctx context.Context, report sqlc.AbuseUserReport, target *sqlc.User) error
}

// currentDeliverer returns the deliverer of the service.
//
// It answers with nothing when the service was built without one, and the
// delivery of the instance is off then.
func (s *Service) currentDeliverer() Deliverer {
	return s.deliverer
}
