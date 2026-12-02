/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package abuse reads and writes the reports of the abuse of an account.
//
// The rules are the ones of the upstream AbuseReportService and of the
// AbuseReportNotificationService
// (packages/backend/src/core/AbuseReportService.ts and
// packages/backend/src/core/AbuseReportNotificationService.ts).
package abuse

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/systemwebhook"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/stream"
)

// Service reads and writes the reports of the abuse of an account.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config

	// deliverer delivers the activities of the reports to the instances of
	// the other networks, and queue holds the jobs of the system hooks.
	deliverer Deliverer
	queue     queue.Backend
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, opts ...ServiceOption) *Service {
	s := &Service{queries: queries, pool: pool, cfg: cfg}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// ServiceOption configures a Service at construction.
type ServiceOption func(*Service)

// WithDeliverer makes the service deliver its activities through the given
// deliverer.
//
// A nil deliverer is ignored, and the service delivers nothing.
func WithDeliverer(d Deliverer) ServiceOption {
	return func(s *Service) {
		if d != nil {
			s.deliverer = d
		}
	}
}

// WithQueue makes the service put its jobs into the given queue.
//
// A nil queue is ignored, and the service runs no job of its own.
func WithQueue(backend queue.Backend) ServiceOption {
	return func(s *Service) {
		if backend != nil {
			s.queue = backend
		}
	}
}

// ListOptions describes a request for a list of the reports of the abuse of an
// account.
type ListOptions struct {
	// Limit is the number of the reports of the list.
	Limit int
	// SinceID is the identifier of the newest report of the list.
	SinceID *string
	// UntilID is the identifier of the oldest report of the list.
	UntilID *string
	// SinceDate is the moment of the newest report of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest report of the list.
	UntilDate *time.Time
	// State keeps only the reports that are handled, or only the ones that are
	// not. An empty value keeps them all.
	State string
	// ReporterOrigin keeps only the reports of the local accounts, or only the
	// ones of the accounts of another instance.
	ReporterOrigin string
	// TargetUserOrigin is the same as ReporterOrigin, for the reported account.
	TargetUserOrigin string
}

// List returns the reports of the abuse that match the given options.
//
// The rules are the ones of the upstream admin/abuse-user-reports endpoint: the
// order of the list is the one of the pagination, and the state and the origin
// of the accounts narrow the list down.
func (s *Service) List(ctx context.Context, opts ListOptions) ([]sqlc.AbuseUserReport, error) {
	// The state and the origins of the accounts narrow the list down, and
	// the moments of the pagination are the identifiers of the rows of the
	// moment, the way the upstream backend reads them.
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	var resolved *bool
	switch opts.State {
	case "resolved":
		value := true
		resolved = &value
	case "unresolved":
		value := false
		resolved = &value
	}

	var reporterLocal, reporterRemote, targetLocal, targetRemote bool
	if opts.ReporterOrigin == "local" {
		reporterLocal = true
	}
	if opts.ReporterOrigin == "remote" {
		reporterRemote = true
	}
	if opts.TargetUserOrigin == "local" {
		targetLocal = true
	}
	if opts.TargetUserOrigin == "remote" {
		targetRemote = true
	}

	params := sqlc.AbuseReportListParams{
		Resolved:         resolved,
		ReporterLocal:    reporterLocal,
		ReporterRemote:   reporterRemote,
		TargetUserLocal:  targetLocal,
		TargetUserRemote: targetRemote,
		SinceID:          bounds.SinceID,
		UntilID:          bounds.UntilID,
		Limit:            int32(opts.Limit),
	}

	// The list walks up when the caller names the row it starts at and
	// nothing that ends it, the way the upstream backend walks a list up.
	if bounds.Ascending {
		return s.queries.AbuseReportListAsc(ctx,
			sqlc.AbuseReportListAscParams(params))
	}
	return s.queries.AbuseReportList(ctx, params)
}

// FindByID returns the report of the abuse with the given identifier.
//
// It returns nil when there is no such report.
func (s *Service) FindByID(ctx context.Context, id string) (*sqlc.AbuseUserReport, error) {
	report, err := s.queries.AbuseReportOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("abuse: look up the report: %w", err)
	}
	return &report, nil
}

// Resolve marks a report as handled and assigns it to the moderator that
// handled it.
//
// The rules are the ones of the upstream AbuseReportService.resolve.
func (s *Service) Resolve(ctx context.Context, id, moderatorID string, resolvedAs *string) (*sqlc.AbuseUserReport, error) {
	if err := s.queries.AbuseReportResolve(ctx, sqlc.AbuseReportResolveParams{
		AssigneeID: &moderatorID,
		ResolvedAs: resolvedAs,
		ID:         id,
	}); err != nil {
		return nil, fmt.Errorf("abuse: resolve the report: %w", err)
	}

	return s.FindByID(ctx, id)
}

// Forward sends a report of the abuse to the instance of the reported account
// and marks the report as forwarded.
//
// The report is delivered before it is marked, because a report that carries
// the mark is never forwarded again: a delivery that failed leaves the mark
// alone, so that the moderator may try it again. The upstream backend marks the
// report first and delivers it afterwards, and a delivery that fails there
// leaves a report that no instance ever receives.
//
// Source: packages/backend/src/core/AbuseReportService.ts:137
func (s *Service) Forward(ctx context.Context, report *sqlc.AbuseUserReport) error {
	target, err := user.NewService(s.pool, s.queries, s.cfg).FindByID(ctx, report.TargetUserID)
	if err != nil {
		return err
	}
	if target == nil {
		return fmt.Errorf("abuse: the account %s of the report is missing", report.TargetUserID)
	}

	if d := s.currentDeliverer(); d != nil {
		if err := d.DeliverReport(ctx, *report, target); err != nil {
			return fmt.Errorf("abuse: forward the report: %w", err)
		}
	}

	if err := s.queries.AbuseReportForward(ctx, report.ID); err != nil {
		return fmt.Errorf("abuse: mark the report as forwarded: %w", err)
	}
	report.Forwarded = true

	return nil
}

// UpdateModerationNote writes the note of the moderator about a report.
//
// A note that is not there leaves the note of the report alone, the way the
// upstream backend does.
func (s *Service) UpdateModerationNote(ctx context.Context, id string, note *string) error {
	if note == nil {
		return nil
	}

	if err := s.queries.AbuseReportSetModerationNote(ctx, sqlc.AbuseReportSetModerationNoteParams{
		Note: *note,
		ID:   id,
	}); err != nil {
		return fmt.Errorf("abuse: write the note of the moderator: %w", err)
	}
	return nil
}

// Pack renders a report of the abuse in the packed form that the API returns.
//
// The rules are the ones of the upstream AbuseUserReportEntityService: the
// accounts of the report are packed in the detailed schema of the upstream
// backend, and the moment of the report is the one of its identifier.
func (s *Service) Pack(ctx context.Context, report *sqlc.AbuseUserReport) (map[string]any, error) {
	packed, err := s.PackMany(ctx, []sqlc.AbuseUserReport{*report})
	if err != nil {
		return nil, err
	}
	return packed[0], nil
}

// PackMany renders a list of reports in one batch.
//
// The accounts of every report are read and packed for the whole list rather
// than once per report, so a page costs one round of queries.
func (s *Service) PackMany(ctx context.Context, reports []sqlc.AbuseUserReport) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(reports))
	if len(reports) == 0 {
		return out, nil
	}

	ids := make([]string, 0, 3*len(reports))
	for i := range reports {
		ids = append(ids, reports[i].ReporterID, reports[i].TargetUserID)
		if reports[i].AssigneeID != nil {
			ids = append(ids, *reports[i].AssigneeID)
		}
	}

	accounts := user.NewService(s.pool, s.queries, s.cfg)
	found, err := accounts.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	packed, err := accounts.PackMany(ctx, found, user.PackOptions{Schema: user.SchemaDetailed})
	if err != nil {
		return nil, err
	}
	byID := make(map[string]map[string]any, len(found))
	for i := range found {
		byID[found[i].ID] = packed[i]
	}

	account := func(id string) (map[string]any, error) {
		packed, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("abuse: the account %s is missing", id)
		}
		return packed, nil
	}

	for i := range reports {
		report := &reports[i]

		createdAt, err := mid.ParseAID(report.ID)
		if err != nil {
			return nil, fmt.Errorf("abuse: read the moment of the report: %w", err)
		}

		reporter, err := account(report.ReporterID)
		if err != nil {
			return nil, err
		}

		targetUser, err := account(report.TargetUserID)
		if err != nil {
			return nil, err
		}

		var assignee any
		if report.AssigneeID != nil {
			assignee, err = account(*report.AssigneeID)
			if err != nil {
				return nil, err
			}
		}

		out = append(out, map[string]any{
			"id":             report.ID,
			"createdAt":      isoTime(createdAt),
			"comment":        report.Comment,
			"resolved":       report.Resolved,
			"reporterId":     report.ReporterID,
			"targetUserId":   report.TargetUserID,
			"assigneeId":     report.AssigneeID,
			"reporter":       reporter,
			"targetUser":     targetUser,
			"assignee":       assignee,
			"forwarded":      report.Forwarded,
			"resolvedAs":     report.ResolvedAs,
			"moderationNote": report.ModerationNote,
		})
	}

	return out, nil
}

// Notify sends an event about the reports of the abuse to the webhooks of the
// system that listen to it.
//
// The rules are the ones of the upstream AbuseReportNotificationService.notifySystemWebhook:
// only the webhooks that are used and that listen to the event get it, and the
// webhooks whose recipient is not used get nothing.
func (s *Service) Notify(ctx context.Context, reports []sqlc.AbuseUserReport, eventType string) error {
	if len(reports) == 0 {
		return nil
	}

	excludes, err := s.inactiveWebhookIDs(ctx)
	if err != nil {
		return err
	}

	hooks := systemwebhook.NewService(s.pool, s.queries, s.cfg, systemwebhook.WithQueue(s.queue))

	for i := range reports {
		body, err := s.webhookPayload(ctx, &reports[i])
		if err != nil {
			return err
		}

		if err := hooks.Notify(ctx, eventType, body, systemwebhook.DeliverOptions{
			Excludes: excludes,
		}); err != nil {
			return err
		}
	}

	return nil
}

// NotifyAdminStream tells the moderators about the reports of the abuse.
//
// The rules are the ones of the upstream AbuseReportNotificationService.notifyAdminStream:
// every moderator hears of every report.
func (s *Service) NotifyAdminStream(ctx context.Context, reports []sqlc.AbuseUserReport) error {
	if len(reports) == 0 {
		return nil
	}

	moderators, err := s.moderatorIDs(ctx)
	if err != nil {
		return err
	}

	for id := range moderators {
		for i := range reports {
			report := &reports[i]

			stream.Default.Publish(stream.Event{
				Type: "adminStream",
				Body: stream.AdminStreamEvent{
					UserID: id,
					Type:   stream.EventNewAbuseUserReport,
					Body: map[string]any{
						"id":           report.ID,
						"targetUserId": report.TargetUserID,
						"reporterId":   report.ReporterID,
						"comment":      report.Comment,
					},
				},
			})
		}
	}

	return nil
}

// inactiveWebhookIDs returns the identifiers of the webhooks of the system whose
// recipient is not used.
//
// The rules are the ones of the upstream AbuseReportNotificationService: a
// webhook whose recipient is not used gets no event.
func (s *Service) inactiveWebhookIDs(ctx context.Context) ([]string, error) {
	recipients, err := s.ListRecipients(ctx, RecipientListOptions{
		Method: []string{"webhook"},
	})
	if err != nil {
		return nil, err
	}

	out := []string{}
	for _, recipient := range recipients {
		if !recipient.IsActive && recipient.SystemWebhookID != nil {
			out = append(out, *recipient.SystemWebhookID)
		}
	}
	return out, nil
}

// webhookPayload builds the body of the event of a report of the abuse.
//
// The rules are the ones of the upstream AbuseReportPayload: the accounts of
// the report are packed in the short schema of the upstream backend.
func (s *Service) webhookPayload(ctx context.Context, report *sqlc.AbuseUserReport) (map[string]any, error) {
	reporter, err := s.packLiteUser(ctx, report.ReporterID)
	if err != nil {
		return nil, err
	}

	targetUser, err := s.packLiteUser(ctx, report.TargetUserID)
	if err != nil {
		return nil, err
	}

	var assignee any
	if report.AssigneeID != nil {
		assignee, err = s.packLiteUser(ctx, *report.AssigneeID)
		if err != nil {
			return nil, err
		}
	}

	return map[string]any{
		"id":             report.ID,
		"targetUserId":   report.TargetUserID,
		"targetUser":     targetUser,
		"targetUserHost": report.TargetUserHost,
		"reporterId":     report.ReporterID,
		"reporter":       reporter,
		"reporterHost":   report.ReporterHost,
		"assigneeId":     report.AssigneeID,
		"assignee":       assignee,
		"resolved":       report.Resolved,
		"forwarded":      report.Forwarded,
		"comment":        report.Comment,
		"moderationNote": report.ModerationNote,
		"resolvedAs":     report.ResolvedAs,
	}, nil
}

// packLiteUser packs an account in the short schema of the upstream backend.
func (s *Service) packLiteUser(ctx context.Context, id string) (map[string]any, error) {
	accounts := user.NewService(s.pool, s.queries, s.cfg)

	account, err := accounts.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if account == nil {
		return nil, fmt.Errorf("abuse: the account %s is missing", id)
	}

	return accounts.Pack(ctx, account, user.PackOptions{Schema: user.SchemaLite})
}
