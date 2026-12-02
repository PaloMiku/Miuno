/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package invite reads and writes the invitation codes of the instance.
//
// An invitation code lets an account be made. The rules are the ones of the
// upstream InviteCodeEntityService
// (packages/backend/src/core/entities/InviteCodeEntityService.ts) and of the
// endpoints of the invite domain.
package invite

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/secure"
)

// The errors of the domain of the invitations.
var (
	// ErrNoSuchCode is returned when there is no such invitation code.
	ErrNoSuchCode = errors.New("invite: no such code")
	// ErrAccessDenied is returned when the caller may not delete the code.
	ErrAccessDenied = errors.New("invite: access denied")
	// ErrCantDelete is returned when the code was already used.
	ErrCantDelete = errors.New("invite: the code can not be deleted")
	// ErrExceededLimit is returned when the caller made too many codes.
	ErrExceededLimit = errors.New("invite: the limit of the codes is exceeded")
)

// codeChars is the alphabet of the invitation codes.
//
// The upstream backend draws the codes from the digits and the letters, without
// the ones that look alike.
const codeChars = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

// MailTimeout is the time that the mail of a signup stays valid.
//
// The upstream backend holds the signup that waits for a mail for thirty
// minutes, and it lets the invitation code be used again after that time.
const MailTimeout = 30 * time.Minute

// Service reads and writes the invitation codes of the instance.
type Service struct {
	pool    *db.Pool
	queries *sqlc.Queries
	cfg     *config.Config
	users   *user.Service
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{
		pool:    pool,
		queries: queries,
		cfg:     cfg,
		users:   user.NewService(pool, queries, cfg),
	}
}

// CreateOptions holds the values of a new invitation code.
type CreateOptions struct {
	// CreatedByID is the identifier of the account that makes the code.
	CreatedByID string
	// ExpiresAt is the moment the code stops working at.
	ExpiresAt *time.Time
}

// Create makes a new invitation code.
//
// The rules are the ones of the upstream invite/create endpoint: the code
// carries a random part and a part that holds the minute it was made at, so
// that two codes of the same minute differ.
func (s *Service) Create(ctx context.Context, opts CreateOptions) (*sqlc.RegistrationTicket, error) {
	code, err := generateCode(time.Now())
	if err != nil {
		return nil, err
	}

	var expiresAt pgtype.Timestamptz
	if opts.ExpiresAt != nil {
		expiresAt = sqlc.At(*opts.ExpiresAt)
	}

	ticket := &sqlc.RegistrationTicket{
		ID:          mid.AID(time.Now()),
		Code:        code,
		ExpiresAt:   expiresAt,
		CreatedByID: &opts.CreatedByID,
	}

	if err := s.queries.InviteCreate(ctx, sqlc.InviteCreateParams{
		ID:          ticket.ID,
		Code:        ticket.Code,
		ExpiresAt:   ticket.ExpiresAt,
		CreatedByID: ticket.CreatedByID,
	}); err != nil {
		return nil, fmt.Errorf("invite: write the code: %w", err)
	}

	return ticket, nil
}

// FindByID returns the invitation code with the given identifier.
//
// It returns nil when there is no such code.
func (s *Service) FindByID(ctx context.Context, id string) (*sqlc.RegistrationTicket, error) {
	ticket, err := s.queries.InviteOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("invite: look up the code: %w", err)
	}
	return &ticket, nil
}

// FindByCode returns the invitation code with the given code.
//
// It returns nil when there is no such code.
//
// The rules are the ones of the upstream SignupApiService, which looks the code
// of a signup up by the text of it.
func (s *Service) FindByCode(ctx context.Context, code string) (*sqlc.RegistrationTicket, error) {
	if code == "" {
		return nil, nil
	}

	ticket, err := s.queries.InviteOfCode(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("invite: look the code up: %w", err)
	}
	return &ticket, nil
}

// ClaimOptions configures the reservation of an invitation code.
type ClaimOptions struct {
	// Mail tells whether the signup waits for a mail.
	//
	// The upstream backend lets a code that was reserved more than half an
	// hour ago be reserved again when the signup waits for a mail, as long
	// as no signup waits for it.
	Mail bool
}

// Claim reserves the invitation code for a signup.
//
// It reports whether the code was reserved. The rules are the ones of the
// upstream SignupApiService.claimRegistrationTicket: the code is only
// reserved when no account used it and no other request holds it, so that two
// signups never share a code.
//
// When the signup waits for a mail, a code that was reserved more than
// MailTimeout ago may be reserved again, as long as no signup waits for it.
func (s *Service) Claim(ctx context.Context, id string, opts ClaimOptions) (bool, error) {
	now := sqlc.Now()

	if !opts.Mail {
		count, err := s.queries.InviteClaim(ctx, sqlc.InviteClaimParams{
			UsedAt: now,
			ID:     id,
		})
		if err != nil {
			return false, fmt.Errorf("invite: reserve the code: %w", err)
		}

		return count > 0, nil
	}

	count, err := s.queries.InviteClaimWithMail(ctx, sqlc.InviteClaimWithMailParams{
		UsedAt:  now,
		ID:      id,
		StaleAt: sqlc.At(now.Time.Add(-MailTimeout)),
	})
	if err != nil {
		return false, fmt.Errorf("invite: reserve the code: %w", err)
	}

	return count > 0, nil
}

// BindPending binds a signup that waits for a mail to the invitation code.
//
// The rules are the ones of the upstream SignupApiService, which holds the
// code until the client answers with the code of the mail.
func (s *Service) BindPending(ctx context.Context, id, pendingUserID string) error {
	if err := s.queries.InviteBindPending(ctx, sqlc.InviteBindPendingParams{
		ID:            id,
		PendingUserID: &pendingUserID,
	}); err != nil {
		return fmt.Errorf("invite: bind the signup to the code: %w", err)
	}
	return nil
}

// DetachPending takes the signup that waits for a mail away from the
// invitation code.
//
// It reports whether the code held the signup. The rules are the ones of the
// upstream SignupApiService.claimRegistrationTicket, which takes a signup that
// is too old away from the code, so that the code may be used again.
func (s *Service) DetachPending(ctx context.Context, id, pendingUserID string) (bool, error) {
	count, err := s.queries.InviteDetachPending(ctx, sqlc.InviteDetachPendingParams{
		ID:            id,
		PendingUserID: &pendingUserID,
	})
	if err != nil {
		return false, fmt.Errorf("invite: take the signup away from the code: %w", err)
	}

	return count > 0, nil
}

// FindByPendingUser returns the invitation code that waits for the signup with
// the given identifier.
//
// It returns nil when no code waits for it.
func (s *Service) FindByPendingUser(ctx context.Context, pendingUserID string) (*sqlc.RegistrationTicket, error) {
	if pendingUserID == "" {
		return nil, nil
	}

	ticket, err := s.queries.InviteOfPendingUser(ctx, &pendingUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("invite: look the code up: %w", err)
	}
	return &ticket, nil
}

// Use marks the invitation code as used by an account.
//
// The rules are the ones of the upstream SignupApiService, which binds the
// code to the account that used it and takes the signup that waits for it
// away from it.
func (s *Service) Use(ctx context.Context, id, userID string) error {
	if err := s.queries.InviteUse(ctx, sqlc.InviteUseParams{
		ID:       id,
		UsedByID: &userID,
	}); err != nil {
		return fmt.Errorf("invite: bind the code to the account: %w", err)
	}
	return nil
}

// Release gives the invitation code back.
//
// The rules are the ones of the upstream SignupApiService.releaseRegistrationTicket:
// a code that is bound to an account is not given back.
func (s *Service) Release(ctx context.Context, id string) error {
	if err := s.queries.InviteRelease(ctx, id); err != nil {
		return fmt.Errorf("invite: give the code back: %w", err)
	}
	return nil
}

// Delete takes an invitation code away.
func (s *Service) Delete(ctx context.Context, id string) error {
	if err := s.queries.InviteDelete(ctx, id); err != nil {
		return fmt.Errorf("invite: delete the code: %w", err)
	}
	return nil
}

// ListOptions describes a request for a list of invitation codes.
type ListOptions struct {
	// CreatedByID is the identifier of the account that made the codes.
	CreatedByID string
	// SinceID is the identifier of the newest code of the list.
	SinceID *string
	// UntilID is the identifier of the oldest code of the list.
	UntilID *string
	// SinceDate is the moment of the newest code of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest code of the list.
	UntilDate *time.Time
	// Limit is the number of codes the list holds.
	Limit int
}

// List returns the invitation codes of an account.
//
// The pagination is the one of the upstream QueryService.makePaginationQuery.
func (s *Service) List(ctx context.Context, opts ListOptions) ([]sqlc.RegistrationTicket, error) {
	// The moments of the pagination are the identifiers of the rows of the
	// moment, the way the upstream backend reads them.
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	params := sqlc.InviteListParams{
		CreatedByID: &opts.CreatedByID,
		SinceID:     bounds.SinceID,
		UntilID:     bounds.UntilID,
		Limit:       int32(opts.Limit),
	}
	if bounds.Ascending {
		return s.queries.InviteListAsc(ctx, sqlc.InviteListAscParams(params))
	}
	return s.queries.InviteList(ctx, params)
}

// CountInCycle returns the number of the codes an account made in the last
// cycle.
//
// The rules are the ones of the upstream invite/create and invite/limit
// endpoints: only the codes that were made after the start of the cycle are
// counted.
func (s *Service) CountInCycle(ctx context.Context, createdByID string, cycleMinutes int) (int, error) {
	since := mid.AID(time.Now().Add(-time.Duration(cycleMinutes) * time.Minute))

	count, err := s.queries.InviteCountInCycle(ctx, sqlc.InviteCountInCycleParams{
		Since:       since,
		CreatedByID: &createdByID,
	})
	if err != nil {
		return 0, fmt.Errorf("invite: count the codes: %w", err)
	}
	return int(count), nil
}

// PackOptions configures the packing of an invitation code.
type PackOptions struct {
	// Me is the authenticated caller, or nil for an anonymous request.
	Me *sqlc.User
}

// Pack renders an invitation code in the packed form that the API returns.
//
// The rules are the ones of the upstream InviteCodeEntityService.pack.
func (s *Service) Pack(ctx context.Context, t *sqlc.RegistrationTicket, opts PackOptions) (map[string]any, error) {
	packed, err := s.PackMany(ctx, []sqlc.RegistrationTicket{*t}, opts)
	if err != nil {
		return nil, err
	}
	return packed[0], nil
}

// PackMany renders a list of invitation codes in one batch.
//
// The accounts of the codes are read and packed for the whole list rather than
// once per code, so a page costs one round of queries.
func (s *Service) PackMany(ctx context.Context, tickets []sqlc.RegistrationTicket, opts PackOptions) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(tickets))
	if len(tickets) == 0 {
		return out, nil
	}

	ids := make([]string, 0, 2*len(tickets))
	for i := range tickets {
		if tickets[i].CreatedByID != nil {
			ids = append(ids, *tickets[i].CreatedByID)
		}
		if tickets[i].UsedByID != nil {
			ids = append(ids, *tickets[i].UsedByID)
		}
	}

	found, err := s.users.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	packed, err := s.users.PackMany(ctx, found, user.PackOptions{
		Schema: user.SchemaLite,
		Me:     opts.Me,
	})
	if err != nil {
		return nil, err
	}
	byID := make(map[string]map[string]any, len(found))
	for i := range found {
		byID[found[i].ID] = packed[i]
	}

	for i := range tickets {
		t := &tickets[i]

		createdAt, err := mid.ParseAID(t.ID)
		if err != nil {
			return nil, fmt.Errorf("invite: read the creation time: %w", err)
		}

		var createdBy, usedBy any
		if t.CreatedByID != nil {
			createdBy = byID[*t.CreatedByID]
		}
		if t.UsedByID != nil {
			usedBy = byID[*t.UsedByID]
		}

		out = append(out, map[string]any{
			"id":        t.ID,
			"code":      t.Code,
			"expiresAt": nullableISOString(t.ExpiresAt),
			"createdAt": createdAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
			"createdBy": createdBy,
			"usedBy":    usedBy,
			"usedAt":    nullableISOString(t.UsedAt),
			"used":      sqlc.HasMoment(t.UsedAt),
		})
	}

	return out, nil
}

// generateCode makes the code of an invitation.
//
// The rules are the ones of the upstream generate-invite-code: the code holds
// eight random characters and the minute it was made at, so that two codes of
// the same minute differ.
func generateCode(now time.Time) (string, error) {
	random, err := secure.Rndstr(8, codeChars)
	if err != nil {
		return "", fmt.Errorf("invite: make the code: %w", err)
	}

	n := now.Unix() / 60
	digits := []byte{}
	for {
		digits = append(digits, codeChars[n%int64(len(codeChars))])
		n /= int64(len(codeChars))
		if n == 0 {
			break
		}
	}

	// The upstream implementation holds the digits the other way around.
	for i, j := 0, len(digits)-1; i < j; i, j = i+1, j-1 {
		digits[i], digits[j] = digits[j], digits[i]
	}

	return random + string(digits), nil
}

// nullableISOString renders a time that may be missing.
func nullableISOString(t pgtype.Timestamptz) any {
	if !t.Valid {
		return nil
	}
	return t.Time.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}
