/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package signupapproval keeps the signup that waits for the approval of a
// moderator.
//
// The upstream backend had the same switch before it replaced the approval of
// a signup with the verification of the address of the mail, and it kept the
// signup in the same row as the one that waited for its mail. The port keeps
// the signup in a table of its own instead: the row of `user_pending` may
// complete a signup on the strength of the code of a mail, and a signup that
// waits for a moderator has no code, so the two of them would otherwise be one
// rule with two meanings.
package signupapproval

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// ErrUsernameTaken is returned when a signup that waits already holds the name.
var ErrUsernameTaken = errors.New("signupapproval: the username is taken")

// Pending is a signup that waits for the approval of a moderator.
type Pending struct {
	// ID is the identifier of the signup.
	//
	// It also holds the moment of the signup, the way every identifier of the
	// instance does.
	ID string
	// Username is the name the signup asks for.
	Username string
	// Email is the address of the mail of the signup, when it gave one.
	Email *string
	// Password is the bcrypt hash of the password of the signup.
	Password string
	// Reason is the text the signup wrote to the moderators.
	Reason *string
}

// CreatedAt returns the moment of the signup.
func (p *Pending) CreatedAt() time.Time {
	created, err := mid.ParseAID(p.ID)
	if err != nil {
		return time.Time{}
	}
	return created
}

// Service keeps the signup that waits for the approval of a moderator.
type Service struct {
	queries *sqlc.Queries
}

// New returns a service that reads and writes the given queries.
func New(queries *sqlc.Queries) *Service {
	return &Service{queries: queries}
}

// Create keeps a signup until a moderator answers it.
func (s *Service) Create(ctx context.Context, username string, email *string, passwordHash string, reason *string) (*Pending, error) {
	taken, err := s.Taken(ctx, username)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrUsernameTaken
	}

	id := mid.AID(time.Now())

	err = s.queries.UserPendingApprovalCreate(ctx, sqlc.UserPendingApprovalCreateParams{
		ID:       id,
		Username: username,
		Email:    email,
		Password: passwordHash,
		Reason:   reason,
	})
	if err != nil {
		return nil, fmt.Errorf("signupapproval: write the signup: %w", err)
	}

	return &Pending{
		ID:       id,
		Username: username,
		Email:    email,
		Password: passwordHash,
		Reason:   reason,
	}, nil
}

// Taken tells whether a signup that waits already holds the name.
//
// The name of the instance is unique whatever the case of it, so the search
// lowercases the name of both sides.
func (s *Service) Taken(ctx context.Context, username string) (bool, error) {
	exists, err := s.queries.UserPendingApprovalTaken(ctx, username)
	if err != nil {
		return false, fmt.Errorf("signupapproval: look up the name: %w", err)
	}
	return exists, nil
}

// List returns the signups that wait, the oldest first.
func (s *Service) List(ctx context.Context) ([]Pending, error) {
	rows, err := s.queries.UserPendingApprovalList(ctx)
	if err != nil {
		return nil, fmt.Errorf("signupapproval: read the signups: %w", err)
	}
	out := make([]Pending, 0, len(rows))
	for _, row := range rows {
		out = append(out, Pending{
			ID:       row.ID,
			Username: row.Username,
			Email:    row.Email,
			Password: row.Password,
			Reason:   row.Reason,
		})
	}
	return out, nil
}

// Find returns the signup with the given identifier.
//
// It returns nil when no signup waits under that identifier.
func (s *Service) Find(ctx context.Context, id string) (*Pending, error) {
	row, err := s.queries.UserPendingApprovalFind(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("signupapproval: read the signup: %w", err)
	}
	return &Pending{
		ID:       row.ID,
		Username: row.Username,
		Email:    row.Email,
		Password: row.Password,
		Reason:   row.Reason,
	}, nil
}

// Delete takes the signup away.
//
// A signup that a moderator answered is gone whether the answer was yes or no:
// the account it asked for exists in the first case, and the name it asked for
// is free again in the second. It returns whether a row was there to take
// away, so that two moderators answering the same signup do not both act on
// it.
func (s *Service) Delete(ctx context.Context, id string) (bool, error) {
	rows, err := s.queries.UserPendingApprovalDelete(ctx, id)
	if err != nil {
		return false, fmt.Errorf("signupapproval: take the signup away: %w", err)
	}
	return rows > 0, nil
}
