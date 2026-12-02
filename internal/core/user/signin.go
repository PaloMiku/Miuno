/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// SigninHistoryOptions describes a request for the history of the sign ins of
// an account.
type SigninHistoryOptions struct {
	// SinceID is the identifier of the newest sign in of the list.
	SinceID *string
	// UntilID is the identifier of the oldest sign in of the list.
	UntilID *string
	// SinceDate is the moment of the newest sign in of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest sign in of the list.
	UntilDate *time.Time
	// Limit is the number of sign ins the list holds.
	Limit int
}

// Signin is one sign in of an account.
type Signin struct {
	// ID is the identifier of the sign in.
	ID string
	// CreatedAt is the moment of the sign in.
	CreatedAt time.Time
	// IP is the address the sign in came from.
	IP string
	// Headers are the headers of the request of the sign in.
	Headers map[string]any
	// Success tells whether the sign in was good.
	Success bool
}

// SigninHistory returns the sign ins of an account.
//
// The rules are the ones of the upstream i/signin-history endpoint: the list
// holds the newest sign ins of the account, and the pagination of it is the
// one of the upstream QueryService.
func (s *Service) SigninHistory(ctx context.Context, userID string, opts SigninHistoryOptions) ([]Signin, error) {
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	params := sqlc.UserSigninHistoryParams{
		UserID:  userID,
		SinceID: bounds.SinceID,
		UntilID: bounds.UntilID,
		Limit:   int32(opts.Limit),
	}

	var rows []sqlc.UserSigninHistoryRow
	if bounds.Ascending {
		ascending, err := s.queries.UserSigninHistoryAsc(ctx, sqlc.UserSigninHistoryAscParams(params))
		if err != nil {
			return nil, fmt.Errorf("user: read the sign ins: %w", err)
		}
		for _, row := range ascending {
			rows = append(rows, sqlc.UserSigninHistoryRow(row))
		}
	} else {
		var err error
		rows, err = s.queries.UserSigninHistory(ctx, params)
		if err != nil {
			return nil, fmt.Errorf("user: read the sign ins: %w", err)
		}
	}

	out := make([]Signin, 0, len(rows))

	for _, row := range rows {
		signin := Signin{ID: row.ID, IP: row.IP, Success: row.Success}

		// The moment of the sign in is held by the identifier of it.
		moment, err := mid.ParseAID(signin.ID)
		if err != nil {
			return nil, fmt.Errorf("user: read the moment of the sign in: %w", err)
		}
		signin.CreatedAt = moment

		if len(row.Headers) > 0 {
			if err := json.Unmarshal(row.Headers, &signin.Headers); err != nil {
				return nil, fmt.Errorf("user: read the headers of the sign in: %w", err)
			}
		}

		out = append(out, signin)
	}

	return out, nil
}
