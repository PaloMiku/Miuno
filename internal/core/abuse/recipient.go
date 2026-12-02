/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package abuse

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/systemwebhook"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// recipientColumns lists the columns of the abuse_report_notification_recipient
// table in the order that scanRecipient expects them.
// RecipientOptions describes a recipient of the notifications of the reports of
// the abuse.
type RecipientOptions struct {
	// IsActive reports whether the recipient is used.
	IsActive bool
	// Name is the name of the recipient.
	Name string
	// Method tells how the recipient is told. It holds "email" or "webhook".
	Method string
	// UserID is the identifier of the account of the recipient.
	UserID *string
	// SystemWebhookID is the identifier of the webhook of the system of the
	// recipient.
	SystemWebhookID *string
}

// RecipientListOptions describes a request for a list of the recipients of the
// notifications of the reports of the abuse.
type RecipientListOptions struct {
	// IDs keeps only the recipients with these identifiers.
	IDs []string
	// Method keeps only the recipients that are told by this way.
	//
	// The upstream backend tells the recipients of the mail and the recipients
	// of the webhook apart: the recipients of the mail are the ones of an
	// account and the recipients of the webhook are the ones of a webhook of
	// the system.
	Method []string
}

// ListRecipients returns the recipients of the notifications of the reports of
// the abuse that match the given options.
//
// The rules are the ones of the upstream AbuseReportNotificationService.fetchRecipients:
// a recipient whose account lost the moderator privilege is taken away from the
// database and is not in the list.
func (s *Service) ListRecipients(ctx context.Context, opts RecipientListOptions) ([]sqlc.AbuseReportNotificationRecipient, error) {
	recipients, err := s.queries.AbuseRecipientList(ctx, sqlc.AbuseRecipientListParams{
		IDs:     opts.IDs,
		Methods: opts.Method,
	})
	if err != nil {
		return nil, fmt.Errorf("abuse: list the recipients: %w", err)
	}

	return s.removeUnauthorizedRecipients(ctx, recipients)
}

// FindRecipientByID returns the recipient of the notifications with the given
// identifier.
//
// It returns nil when there is no such recipient.
func (s *Service) FindRecipientByID(ctx context.Context, id string) (*sqlc.AbuseReportNotificationRecipient, error) {
	recipient, err := s.queries.AbuseRecipientOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("abuse: look up the recipient: %w", err)
	}
	return &recipient, nil
}

// CreateRecipient makes a recipient of the notifications of the reports of the
// abuse.
//
// The rules are the ones of the upstream AbuseReportNotificationService.createRecipient.
func (s *Service) CreateRecipient(ctx context.Context, opts RecipientOptions) (*sqlc.AbuseReportNotificationRecipient, error) {
	id := mid.AID(time.Now())

	if err := s.queries.AbuseRecipientCreate(ctx, sqlc.AbuseRecipientCreateParams{
		ID:              id,
		IsActive:        opts.IsActive,
		Name:            opts.Name,
		Method:          opts.Method,
		UserID:          opts.UserID,
		SystemWebhookID: opts.SystemWebhookID,
	}); err != nil {
		return nil, fmt.Errorf("abuse: write the recipient: %w", err)
	}

	return s.FindRecipientByID(ctx, id)
}

// UpdateRecipient changes a recipient of the notifications of the reports of the
// abuse.
//
// The rules are the ones of the upstream AbuseReportNotificationService.updateRecipient:
// every property of the recipient is written.
func (s *Service) UpdateRecipient(ctx context.Context, id string, opts RecipientOptions) (*sqlc.AbuseReportNotificationRecipient, error) {
	if err := s.queries.AbuseRecipientUpdate(ctx, sqlc.AbuseRecipientUpdateParams{
		ID:              id,
		IsActive:        opts.IsActive,
		Name:            opts.Name,
		Method:          opts.Method,
		UserID:          opts.UserID,
		SystemWebhookID: opts.SystemWebhookID,
	}); err != nil {
		return nil, fmt.Errorf("abuse: update the recipient: %w", err)
	}

	return s.FindRecipientByID(ctx, id)
}

// DeleteRecipient takes a recipient of the notifications away.
//
// It returns the recipient that was taken away, or nil when there was none.
//
// The rules are the ones of the upstream AbuseReportNotificationService.deleteRecipient.
func (s *Service) DeleteRecipient(ctx context.Context, id string) (*sqlc.AbuseReportNotificationRecipient, error) {
	recipient, err := s.FindRecipientByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if err := s.queries.AbuseRecipientDelete(ctx, id); err != nil {
		return nil, fmt.Errorf("abuse: delete the recipient: %w", err)
	}

	return recipient, nil
}

// RecipientEmail tells whether the account of a recipient of the mail holds a
// mail address that was verified.
//
// The first value tells whether the profile of the account is there at all.
//
// The rules are the ones of the upstream admin/abuse-report/notification-recipient
// endpoints: the account of a recipient of the mail has to hold a mail address
// that was verified.
func (s *Service) RecipientEmail(ctx context.Context, userID string) (bool, bool, error) {
	row, err := s.queries.AbuseRecipientProfileEmail(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("abuse: look up the profile of the account: %w", err)
	}

	return true, row.Email != nil && *row.Email != "" && row.EmailVerified, nil
}

// PackRecipient renders a recipient of the notifications of the reports of the
// abuse in the packed form that the API returns.
//
// The rules are the ones of the upstream AbuseReportNotificationRecipientEntityService:
// the account of the recipient is packed in the short schema of the upstream
// backend and the webhook of the system of the recipient in the shape of the
// upstream backend.
func (s *Service) PackRecipient(ctx context.Context, recipient *sqlc.AbuseReportNotificationRecipient) (map[string]any, error) {
	out := map[string]any{
		"id":        recipient.ID,
		"isActive":  recipient.IsActive,
		"updatedAt": isoTime(sqlc.Moment(recipient.UpdatedAt)),
		"name":      recipient.Name,
		"method":    recipient.Method,
	}

	if recipient.UserID != nil {
		packed, err := s.packLiteUser(ctx, *recipient.UserID)
		if err != nil {
			return nil, err
		}
		out["userId"] = *recipient.UserID
		out["user"] = packed
	}

	if recipient.SystemWebhookID != nil {
		hooks := systemwebhook.NewService(s.pool, s.queries, s.cfg, systemwebhook.WithQueue(s.queue))

		webhook, err := hooks.FindByID(ctx, *recipient.SystemWebhookID)
		if err != nil {
			return nil, err
		}
		if webhook == nil {
			return nil, fmt.Errorf("abuse: the webhook of the system %s is missing", *recipient.SystemWebhookID)
		}

		out["systemWebhookId"] = *recipient.SystemWebhookID
		out["systemWebhook"] = hooks.Pack(webhook)
	}

	return out, nil
}

// removeUnauthorizedRecipients takes the recipients whose account lost the
// moderator privilege away from the database.
//
// The rules are the ones of the upstream AbuseReportNotificationService.removeUnauthorizedRecipientUsers:
// a recipient of an account that is no longer a moderator is deleted, and the
// list holds the recipients of the webhooks and the recipients of the accounts
// that are still moderators, in the order of their identifiers.
func (s *Service) removeUnauthorizedRecipients(ctx context.Context, recipients []sqlc.AbuseReportNotificationRecipient) ([]sqlc.AbuseReportNotificationRecipient, error) {
	userRecipients := []sqlc.AbuseReportNotificationRecipient{}
	for _, recipient := range recipients {
		if recipient.UserID != nil {
			userRecipients = append(userRecipients, recipient)
		}
	}
	if len(userRecipients) == 0 {
		return recipients, nil
	}

	moderators, err := s.moderatorIDs(ctx)
	if err != nil {
		return nil, err
	}

	authorized := []sqlc.AbuseReportNotificationRecipient{}
	unauthorized := []string{}
	for _, recipient := range userRecipients {
		if moderators[*recipient.UserID] {
			authorized = append(authorized, recipient)
			continue
		}
		unauthorized = append(unauthorized, recipient.ID)
	}

	if len(unauthorized) > 0 {
		if err := s.queries.AbuseRecipientDeleteMany(ctx, unauthorized); err != nil {
			return nil, fmt.Errorf("abuse: take the unauthorized recipients away: %w", err)
		}
	}

	nonUserRecipients := []sqlc.AbuseReportNotificationRecipient{}
	for _, recipient := range recipients {
		if recipient.UserID == nil {
			nonUserRecipients = append(nonUserRecipients, recipient)
		}
	}

	out := slices.Concat(nonUserRecipients, authorized)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// moderatorIDs returns the accounts that hold the moderator privilege, the
// administrators included.
//
// The rules are the ones of the upstream RoleService.getModeratorIds: the
// accounts of a role of a moderator or of an administrator are the moderators,
// and an assignment whose time is over no longer counts.
//
// The upstream backend leaves the first account of the instance out of the list,
// because its setup gives that account an administrator role. The port has no
// such setup, so the first account of the instance is named here.
func (s *Service) moderatorIDs(ctx context.Context) (map[string]bool, error) {
	ids, err := s.queries.AbuseModeratorIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("abuse: read the moderators: %w", err)
	}

	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}

	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	if instance.RootUserID != nil {
		out[*instance.RootUserID] = true
	}

	return out, nil
}

// isoTime renders a moment the way the JavaScript toISOString does.
func isoTime(t time.Time) string {
	return t.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}
