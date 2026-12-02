/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package account holds the parts of the life of an account that need a proof
// of the caller.
//
// The upstream backend keeps the request for a new password in the table
// password_reset_request, the signup that waits for a mail in the table
// user_pending, and the code of the verification of an address in the profile
// of the account. The port keeps the same tables and the same columns, so that
// the rows of the upstream backend stay readable.
package account

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/passwd"
	"github.com/PaloMiku/miuno/internal/secure"
)

// RequestTimeout is the time a request for a new password and a signup that
// waits for a mail stay valid.
//
// The upstream backend uses thirty minutes for both of them.
const RequestTimeout = 30 * time.Minute

// The errors of the service.
var (
	// ErrNoSuchRequest is returned when no request matches.
	ErrNoSuchRequest = errors.New("account: no such request")
	// ErrRequestExpired is returned when a request is too old.
	ErrRequestExpired = errors.New("account: the request expired")
	// ErrNoSuchCode is returned when no account waits for the code.
	ErrNoSuchCode = errors.New("account: no such code")
)

// Service holds the requests of the accounts.
type Service struct {
	pool    *db.Pool
	queries *sqlc.Queries
}

// New returns a service that reads from the given pool and the queries the
// compiler wrote.
func New(pool *db.Pool, queries *sqlc.Queries) *Service {
	return &Service{pool: pool, queries: queries}
}

// PasswordResetRequest is a request for a new password.
type PasswordResetRequest struct {
	// ID is the identifier of the request.
	ID string
	// Token is the token that the client sends to the reset endpoint.
	Token string
	// UserID is the account the request belongs to.
	UserID string
	// CreatedAt is the moment the request was made.
	CreatedAt time.Time
}

// RequestPasswordReset makes a request for a new password.
//
// It returns nil when nothing was made. The upstream backend ignores a
// request for an account that does not exist, for an address of a mail that
// does not match the one of the account, and for an address of a mail that is
// not verified, so that the endpoint does not tell the caller which of the
// three it was.
//
// The upstream backend looks the account up with the host of it, so that the
// accounts of the other instances are left out. This build has no other
// instance, so every account is a local one.
func (s *Service) RequestPasswordReset(ctx context.Context, username, email string) (*PasswordResetRequest, error) {
	userID, err := s.queries.UserOfUsernameLower(ctx, strings.ToLower(username))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("account: look up the account: %w", err)
	}

	profile, err := s.queries.UserProfileEmailOfUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("account: look up the profile: %w", err)
	}
	if profile.Email == nil || *profile.Email != email || !profile.EmailVerified {
		return nil, nil
	}

	// The upstream backend draws the token of the request from the
	// lowercase alphanumeric alphabet, so that the link of the mail holds
	// no character that a browser has to escape.
	token, err := secure.Lower(64)
	if err != nil {
		return nil, fmt.Errorf("account: draw the token: %w", err)
	}

	now := time.Now()
	id := mid.AID(now)

	if err := s.queries.PasswordResetRequestCreate(ctx, sqlc.PasswordResetRequestCreateParams{
		ID:     id,
		Token:  token,
		UserID: userID,
	}); err != nil {
		return nil, fmt.Errorf("account: insert the request: %w", err)
	}

	return &PasswordResetRequest{
		ID:        id,
		Token:     token,
		UserID:    userID,
		CreatedAt: now,
	}, nil
}

// ResetPassword sets the password of the account of a request.
//
// It returns ErrNoSuchRequest when no request holds the token, and
// ErrRequestExpired when the request is too old. The upstream backend looks
// the request up with a method that throws when there is none, and it throws
// when the request is too old, so both cases end in an internal error there.
func (s *Service) ResetPassword(ctx context.Context, token, password string) error {
	request, err := s.queries.PasswordResetRequestOfToken(ctx, token)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoSuchRequest
	}
	if err != nil {
		return fmt.Errorf("account: look up the request: %w", err)
	}
	id, userID := request.ID, request.UserID

	created, err := mid.ParseAID(id)
	if err != nil {
		return fmt.Errorf("account: read the moment of the request: %w", err)
	}
	if time.Since(created) > RequestTimeout {
		return ErrRequestExpired
	}

	hash, err := passwd.Hash(password)
	if err != nil {
		return fmt.Errorf("account: hash the password: %w", err)
	}

	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		// The new password and the taking away of the request
		// are written together: a request that stays behind after its
		// password changed would let the same token be used
		// twice.
		q := s.queries.WithTx(tx)

		if err := q.UserProfileSetPassword(ctx, sqlc.UserProfileSetPasswordParams{
			Password: &hash,
			UserID:   userID,
		}); err != nil {
			return fmt.Errorf("account: set the password: %w", err)
		}

		// The upstream backend takes the request away, so that a token
		// may be used only once.
		if err := q.PasswordResetRequestDelete(ctx, id); err != nil {
			return fmt.Errorf("account: take the request away: %w", err)
		}

		return nil
	})
}

// VerifyEmail verifies the address of the mail of an account.
//
// It returns the identifier of the account, or ErrNoSuchCode when no account
// waits for the code.
func (s *Service) VerifyEmail(ctx context.Context, code string) (string, error) {
	userID, err := s.queries.UserProfileOfVerifyCode(ctx, &code)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNoSuchCode
	}
	if err != nil {
		return "", fmt.Errorf("account: look up the code: %w", err)
	}

	if err := s.queries.UserProfileVerifyEmail(ctx, userID); err != nil {
		return "", fmt.Errorf("account: verify the address: %w", err)
	}

	return userID, nil
}

// PendingSignup is a signup that waits for a mail.
type PendingSignup struct {
	// ID is the identifier of the signup.
	ID string
	// Code is the code that the client sends to the completion endpoint.
	Code string
	// Username is the username of the account the signup makes.
	Username string
	// Email is the address of the mail of the account the signup makes.
	Email string
	// Password is the bcrypt hash of the password of the account.
	Password string
}

// CreatePendingSignup makes a signup that waits for a mail.
//
// The rules are the ones of the upstream SignupApiService, which keeps the
// name, the address of the mail and the hash of the password until the client
// answers with the code of the mail.
func (s *Service) CreatePendingSignup(
	ctx context.Context,
	username, email, passwordHash, code string,
) (*PendingSignup, error) {
	now := time.Now()
	id := mid.AID(now)

	if err := s.queries.UserPendingCreate(ctx, sqlc.UserPendingCreateParams{
		ID:       id,
		Code:     code,
		Username: username,
		Email:    email,
		Password: passwordHash,
	}); err != nil {
		return nil, fmt.Errorf("account: write the pending signup: %w", err)
	}

	return &PendingSignup{
		ID:       id,
		Code:     code,
		Username: username,
		Email:    email,
		Password: passwordHash,
	}, nil
}

// PendingSignup returns the signup that waits for the given code.
//
// It returns ErrNoSuchRequest when no signup holds the code, and
// ErrRequestExpired when the signup is too old.
func (s *Service) PendingSignup(ctx context.Context, code string) (*PendingSignup, error) {
	row, err := s.queries.UserPendingOfCode(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSuchRequest
	}
	if err != nil {
		return nil, fmt.Errorf("account: look up the signup: %w", err)
	}
	pending := PendingSignup{
		ID:       row.ID,
		Code:     row.Code,
		Username: row.Username,
		Email:    row.Email,
		Password: row.Password,
	}

	created, err := mid.ParseAID(pending.ID)
	if err != nil {
		return nil, fmt.Errorf("account: read the moment of the signup: %w", err)
	}
	if time.Since(created) > RequestTimeout {
		return nil, ErrRequestExpired
	}

	return &pending, nil
}

// DeletePendingSignup takes a signup away.
//
// The upstream backend takes the pending signup away once the account is
// made, so that the code may be used only once.
func (s *Service) DeletePendingSignup(ctx context.Context, id string) error {
	if err := s.queries.UserPendingDelete(ctx, id); err != nil {
		return fmt.Errorf("account: take the signup away: %w", err)
	}
	return nil
}
