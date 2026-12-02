/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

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

// SQLRemoteAccountStore reads the accounts of the other instances out of the
// database of the instance.
//
// The upstream backend reads them with the service `ApDbResolverService`, and
// the port reads them with the query of this file.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
type SQLRemoteAccountStore struct {
	// Pool is the database connection pool of the instance.
	Pool *db.Pool

	// Queries are the queries of the compiler of the queries.
	Queries *sqlc.Queries
}

// FindByURI returns the account of another instance with the given address.
//
// It returns nil when the instance holds no such account.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func (s *SQLRemoteAccountStore) FindByURI(ctx context.Context, uri string) (*RemoteAccount, error) {
	account, err := queriesOf(s.Pool, s.Queries).FederationRemoteUserOfURIActive(ctx, &uri)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("activitypub: read the account of the other instance: %w", err)
	}

	return remoteAccountOf(&account), nil
}

// remoteAccountOf builds the account of another instance out of the row of
// it.
//
// The upstream backend holds the accounts of the other instances as the model
// `MiRemoteUser`, and the port holds the fields of it that the models of the
// federation need.
//
// Source: packages/backend/src/models/User.ts
func remoteAccountOf(account *sqlc.User) *RemoteAccount {
	if account == nil {
		return nil
	}

	out := &RemoteAccount{
		ID:            account.ID,
		Username:      account.Username,
		UsernameLower: account.UsernameLower,
		IsSuspended:   account.IsSuspended,
		IsLocked:      account.IsLocked,
		IsBot:         account.IsBot,
		IsCat:         account.IsCat,
		Name:          account.Name,
		SharedInbox:   account.SharedInbox,
		FollowersURI:  account.FollowersURI,
		Featured:      account.Featured,
		MovedToURI:    account.MovedToURI,
		Tags:          account.Tags,
		Emojis:        account.Emojis,
	}

	if account.Host != nil {
		out.Host = *account.Host
	}
	if account.URI != nil {
		out.URI = *account.URI
	}
	if account.Inbox != nil {
		out.Inbox = *account.Inbox
	}

	return out
}
