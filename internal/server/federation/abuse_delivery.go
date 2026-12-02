/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"fmt"

	"github.com/PaloMiku/miuno/internal/core/systemaccount"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// DeliverReport sends a report of the abuse to the instance of the reported
// account.
//
// The upstream backend writes the report in the name of the account of the
// actor of the instance, so that the moderator who forwarded the report stays
// hidden, and it sends the report to the inbox of the reported account.
//
// Source: packages/backend/src/core/AbuseReportService.ts:137
func (s *Service) DeliverReport(ctx context.Context, report sqlc.AbuseUserReport, target *sqlc.User) error {
	deliverer := s.deliverer
	if deliverer == nil {
		return nil
	}

	// The report names the account by the address of it. An account of another
	// instance without an address is an account that this instance cannot tell
	// the other one about, and the report stays unforwarded rather than being
	// marked as sent to an instance that never heard of it.
	if target.URI == nil || *target.URI == "" {
		return fmt.Errorf("federation: the account %s of the report holds no address", target.ID)
	}

	pool := s.database()
	if pool == nil {
		return fmt.Errorf("federation: the database of the instance is not open")
	}

	actor, err := s.deps.SystemAccounts.Fetch(ctx, systemaccount.KindActor)
	if err != nil {
		return fmt.Errorf("federation: read the account of the actor: %w", err)
	}

	flag := s.renderer.RenderFlag(actor.ID, *target.URI, report.Comment)

	return deliverer.DeliverToUser(ctx, actor.ID, s.renderer.AddContext(flag), remoteAccountOf(target))
}
