/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"fmt"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// SQLFollowerStore reads the inboxes of the accounts of the other instances
// that follow an account of the instance.
//
// The upstream backend reads them out of the table of the relations of the
// instance, and it keeps them beside the relation, so that a query may read
// them without joining the table of the accounts.
//
// The port reads them with the query of this file, because the models of the
// instance are still being ported.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
type SQLFollowerStore struct {
	// Pool is the database connection pool of the instance.
	Pool *db.Pool

	// Queries are the queries of the compiler of the queries.
	Queries *sqlc.Queries
}

// FindFollowerInboxes returns the inboxes of the accounts of the other
// instances that follow the account with the identifier.
//
// It returns nothing when the account has no followers of another instance.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
func (s *SQLFollowerStore) FindFollowerInboxes(ctx context.Context, followeeID string) ([]FollowerInbox, error) {
	// The upstream backend asks for the relations whose follower lives on
	// another instance, and it reads the inbox of the follower and the shared
	// inbox of the instance of it.
	rows, err := queriesOf(s.Pool, s.Queries).FederationFollowerInboxes(ctx, followeeID)
	if err != nil {
		return nil, fmt.Errorf("activitypub: read the inboxes of the followers: %w", err)
	}

	out := []FollowerInbox{}
	for _, row := range rows {
		entry := FollowerInbox{}
		if row.FollowerInbox != nil {
			entry.Inbox = *row.FollowerInbox
		}
		if row.FollowerSharedInbox != nil {
			value := *row.FollowerSharedInbox
			entry.SharedInbox = &value
		}

		out = append(out, entry)
	}

	return out, nil
}
