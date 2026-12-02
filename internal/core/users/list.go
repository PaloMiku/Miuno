/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package users

import (
	"context"
	"time"

	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The moment that tells an active account from an inactive one.
//
// The value is the one of the upstream users endpoint.
const aliveThreshold = 5 * 24 * time.Hour

// ListOptions describes a list of the accounts of the instance.
type ListOptions struct {
	// Limit is the number of accounts the list holds.
	Limit int
	// Offset is the number of accounts the list skips.
	Offset int
	// Sort is the order of the list.
	//
	// It holds `+follower`, `-follower`, `+createdAt`, `-createdAt`,
	// `+updatedAt` or `-updatedAt`.
	Sort string
	// State tells which accounts the list holds.
	//
	// It holds `all` or `alive`.
	State string
	// Origin names the instances the accounts live on.
	//
	// It holds `local`, `remote` or `combined`.
	Origin string
	// Hostname names the instance of the accounts.
	Hostname *string
	// Me is the account that asks for the list.
	//
	// The accounts it muted and the accounts that block it or that it blocks
	// are left out of the list.
	Me *sqlc.User
}

// List returns the accounts of the instance.
//
// The rules are the ones of the upstream users endpoint: only the accounts
// that may be found by everybody are in the list, and the order of the list
// follows the sort the caller asked for.
func (s *Service) List(ctx context.Context, opts ListOptions) ([]*sqlc.User, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}
	offset := opts.Offset
	if offset < 0 {
		offset = 0
	}

	params := sqlc.UserListExplorableParams{
		Alive:      opts.State == "alive",
		AliveSince: sqlc.At(time.Now().Add(-aliveThreshold)),
		Sort:       opts.Sort,
		Limit:      int32(limit),
		Offset:     int32(offset),
	}

	// The upstream backend keeps the accounts of the other instances apart
	// from the accounts of this one, and it keeps the accounts of the instance
	// of the host that the caller names.
	if opts.Origin == "local" || opts.Origin == "remote" {
		origin := opts.Origin
		params.Origin = &origin
	}
	if opts.Hostname != nil {
		host := federatedinstance.ToPuny(*opts.Hostname)
		params.Host = &host
	}
	if opts.Me != nil {
		params.MeID = &opts.Me.ID
	}

	accounts, err := s.queries.UserListExplorable(ctx, params)
	if err != nil {
		return nil, err
	}

	out := make([]*sqlc.User, 0, len(accounts))
	for i := range accounts {
		out = append(out, &accounts[i])
	}
	return out, nil
}
