/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package systemwebhook reads and writes the webhooks of the system.
//
// A system webhook tells the administration of the instance about the events of
// the instance. The rules are the ones of the upstream SystemWebhookService
// (packages/backend/src/core/SystemWebhookService.ts) and of the
// SystemWebhookEntityService.
package systemwebhook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/webhookqueue"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/netguard"
)

// EventTypes lists the events that a system webhook may listen to.
//
// The list is the one of the upstream backend, so that a client of the upstream
// backend may ask for an event that the port does not send.
var EventTypes = []string{
	"abuseReport",
	"abuseReportResolved",
	"userCreated",
	"inactiveModeratorsWarning",
	"inactiveModeratorsInvitationOnlyChanged",
}

// IsEventType reports whether the name is the name of an event that a system
// webhook may listen to.
func IsEventType(name string) bool {
	for _, candidate := range EventTypes {
		if candidate == name {
			return true
		}
	}
	return false
}

// deliveryTimeout is the time the instance waits for the answer of a webhook.
//
// The upstream backend hands the request to a queue, so the caller of the
// endpoint never waits for it. The port sends the request right away, so it has
// to give up at some point.
const deliveryTimeout = 10 * time.Second

// Service reads and writes the webhooks of the system.
type Service struct {
	pool    *db.Pool
	queries *sqlc.Queries
	cfg     *config.Config

	// queue holds the deliveries of the hooks. A service without one sends
	// the events in the process.
	queue queue.Backend
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, opts ...ServiceOption) *Service {
	s := &Service{pool: pool, queries: queries, cfg: cfg}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// ServiceOption configures a Service at construction.
type ServiceOption func(*Service)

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

// CreateOptions describes a system webhook to make.
type CreateOptions struct {
	// IsActive reports whether the webhook is used.
	IsActive bool
	// Name is the name of the webhook.
	Name string
	// On holds the events the webhook listens to.
	On []string
	// URL is the address the events are sent to.
	URL string
	// Secret is the value that proves that the event comes from the instance.
	Secret string
}

// Create makes a system webhook.
//
// The rules are the ones of the upstream SystemWebhookService.
func (s *Service) Create(ctx context.Context, opts CreateOptions) (*sqlc.SystemWebhook, error) {
	now := sqlc.Now()
	id := mid.AID(now.Time)

	events := opts.On
	if events == nil {
		events = []string{}
	}

	err := s.queries.SystemWebhookCreate(ctx, sqlc.SystemWebhookCreateParams{
		ID:        id,
		IsActive:  opts.IsActive,
		UpdatedAt: now,
		Name:      opts.Name,
		On:        events,
		URL:       opts.URL,
		Secret:    opts.Secret,
	})
	if err != nil {
		return nil, fmt.Errorf("systemwebhook: insert the webhook: %w", err)
	}

	return s.FindByID(ctx, id)
}

// UpdateOptions describes a change of a system webhook.
//
// Every property is written, the way the upstream backend writes them.
type UpdateOptions struct {
	// IsActive reports whether the webhook is used.
	IsActive bool
	// Name is the name of the webhook.
	Name string
	// On holds the events the webhook listens to.
	On []string
	// URL is the address the events are sent to.
	URL string
	// Secret is the value that proves that the event comes from the instance.
	Secret string
}

// Update changes a system webhook.
//
// The rules are the ones of the upstream SystemWebhookService.
func (s *Service) Update(ctx context.Context, id string, opts UpdateOptions) (*sqlc.SystemWebhook, error) {
	now := sqlc.Now()

	events := opts.On
	if events == nil {
		events = []string{}
	}

	err := s.queries.SystemWebhookUpdate(ctx, sqlc.SystemWebhookUpdateParams{
		ID:        id,
		UpdatedAt: now,
		IsActive:  opts.IsActive,
		Name:      opts.Name,
		On:        events,
		URL:       opts.URL,
		Secret:    opts.Secret,
	})
	if err != nil {
		return nil, fmt.Errorf("systemwebhook: update the webhook: %w", err)
	}

	return s.FindByID(ctx, id)
}

// Delete takes a system webhook away.
//
// The rules are the ones of the upstream SystemWebhookService.
func (s *Service) Delete(ctx context.Context, id string) error {
	if err := s.queries.SystemWebhookDelete(ctx, id); err != nil {
		return fmt.Errorf("systemwebhook: delete the webhook: %w", err)
	}
	return nil
}

// FindByID returns the system webhook with the given identifier.
//
// It returns nil when there is no such webhook.
func (s *Service) FindByID(ctx context.Context, id string) (*sqlc.SystemWebhook, error) {
	row, err := s.queries.SystemWebhookOf(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("systemwebhook: look up the webhook: %w", err)
	}
	return &row, nil
}

// ListOptions describes a request for a list of system webhooks.
type ListOptions struct {
	// IDs keeps only the webhooks with these identifiers.
	IDs []string
	// IsActive keeps only the webhooks that are used, or only the ones that
	// are not.
	IsActive *bool
	// On keeps only the webhooks that listen to all of these events.
	On []string
}

// List returns the system webhooks that match the given options.
//
// The rules are the ones of the upstream SystemWebhookService: a webhook that
// listens to every event of the caller is in the list.
func (s *Service) List(ctx context.Context, opts ListOptions) ([]sqlc.SystemWebhook, error) {
	params := sqlc.SystemWebhookListParams{
		IsActive: opts.IsActive,
	}
	if len(opts.IDs) > 0 {
		params.IDs = opts.IDs
	}
	if len(opts.On) > 0 {
		params.On = opts.On
	}

	rows, err := s.queries.SystemWebhookList(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("systemwebhook: list the webhooks: %w", err)
	}
	return rows, nil
}

// Pack renders a system webhook in the packed form that the API returns.
//
// The rules are the ones of the upstream SystemWebhookEntityService.
func (s *Service) Pack(webhook *sqlc.SystemWebhook) map[string]any {
	events := webhook.On
	if events == nil {
		events = []string{}
	}

	return map[string]any{
		"id":           webhook.ID,
		"isActive":     webhook.IsActive,
		"updatedAt":    sqlc.Moment(webhook.UpdatedAt).UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		"latestSentAt": nullableISOString(webhook.LatestSentAt),
		"latestStatus": nullableInt(webhook.LatestStatus),
		"name":         webhook.Name,
		"on":           events,
		"url":          webhook.URL,
		"secret":       webhook.Secret,
	}
}

// DeliverOptions describes the delivery of an event to the webhooks of the
// system.
type DeliverOptions struct {
	// Excludes holds the identifiers of the webhooks that get nothing.
	Excludes []string
}

// Notify sends an event to the webhooks of the system that listen to it.
//
// The rules are the ones of the upstream SystemWebhookService.enqueueSystemWebhook:
// only the webhooks that are used and that listen to the event get it, and the
// webhooks that the caller excludes get nothing.
//
// The upstream backend hands the event to a queue, so the caller of the
// endpoint never waits for it. The port sends the events right away.
func (s *Service) Notify(ctx context.Context, eventType string, content map[string]any, opts DeliverOptions) error {
	excludes := opts.Excludes
	if excludes == nil {
		excludes = []string{}
	}

	rows, err := s.queries.SystemWebhookOfEvent(ctx, sqlc.SystemWebhookOfEventParams{
		Event:    eventType,
		Excludes: excludes,
	})
	if err != nil {
		return fmt.Errorf("systemwebhook: read the webhooks of the event: %w", err)
	}

	targets := rows

	backend := s.currentQueue()

	for i := range targets {
		if backend != nil {
			if err := s.enqueue(ctx, backend, &targets[i], eventType, content); err != nil {
				return err
			}
			continue
		}

		if err := s.Deliver(ctx, &targets[i], eventType, content); err != nil {
			return err
		}
	}

	return nil
}

// deliverAttempts is the number of the attempts a delivery of a webhook of
// the instance may make before the queue gives up on it. The value is the
// one of the upstream QueueService, which answers with it when the caller
// names none (packages/backend/src/core/QueueService.ts:
// systemWebhookDeliver).
const deliverAttempts = 4

// enqueue puts the request of a webhook into the queue of the deliveries of
// the webhooks of the instance.
//
// The rules are the ones of the upstream systemWebhookDeliver of the service
// `QueueService`.
func (s *Service) enqueue(ctx context.Context, backend queue.Backend, target *sqlc.SystemWebhook, eventType string, content map[string]any) error {
	eventID, err := queue.NewEventID()
	if err != nil {
		return fmt.Errorf("systemwebhook: name the event of the delivery: %w", err)
	}

	data := map[string]any{
		"type":      eventType,
		"content":   content,
		"webhookId": target.ID,
		"to":        target.URL,
		"secret":    target.Secret,
		"createdAt": time.Now().UnixMilli(),
		"eventId":   eventID,
	}

	if _, err := backend.Add(ctx, webhookqueue.QueueSystem, target.ID, data, queue.Options{Attempts: deliverAttempts}); err != nil {
		return fmt.Errorf("systemwebhook: put the delivery into the queue: %w", err)
	}
	return nil
}

// Deliver sends a test event to a system webhook.
//
// The rules are the ones of the upstream SystemWebhookDeliverProcessorService:
// the request is a post that holds the event, and it names the instance, the
// webhook and the secret of the webhook.
//
// The upstream backend sends the event from a queue, so the caller of the
// endpoint never waits for it. The port sends it right away.
func (s *Service) Deliver(ctx context.Context, target *sqlc.SystemWebhook, eventType string, content map[string]any) error {
	now := time.Now()

	payload := map[string]any{
		"server":    s.cfg.URL,
		"hookId":    target.ID,
		"eventId":   mid.AID(now),
		"createdAt": now.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		"type":      eventType,
		"body":      content,
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("systemwebhook: encode the event: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.URL, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("systemwebhook: build the request: %w", err)
	}
	req.Header.Set("User-Agent", "Misskey-Hooks")
	req.Header.Set("X-Misskey-Host", s.cfg.Host)
	req.Header.Set("X-Misskey-Hook-Id", target.ID)
	req.Header.Set("X-Misskey-Hook-Secret", target.Secret)
	req.Header.Set("Content-Type", "application/json")

	// The address of the webhook is written by an administrator, so the
	// request is sent through the guard of the private networks all the
	// same: a webhook that names the address of a service of the machine, or
	// of the network of it, is a webhook that reaches that service.
	allowed := []string{}
	if s.cfg != nil {
		allowed = s.cfg.AllowedPrivateNetworks
	}
	client := &http.Client{
		Timeout: deliveryTimeout,
		Transport: &http.Transport{
			DialContext: netguard.New(allowed).DialContext,
		},
	}
	res, err := client.Do(req)
	if err != nil {
		s.recordDelivery(ctx, target.ID, now, 1)
		return fmt.Errorf("systemwebhook: send the event: %w", err)
	}
	defer res.Body.Close()
	// The body of the answer is of no use, but it has to be read, so that the
	// connection may be reused.
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))

	s.recordDelivery(ctx, target.ID, now, res.StatusCode)
	return nil
}

// recordDelivery writes the moment of the last request and its status to a
// system webhook.
//
// The upstream backend writes them as well, even when the request failed.
func (s *Service) recordDelivery(ctx context.Context, webhookID string, sentAt time.Time, status int) {
	code := int32(status)
	err := s.queries.SystemWebhookRecordDelivery(ctx, sqlc.SystemWebhookRecordDeliveryParams{
		ID:           webhookID,
		LatestSentAt: sqlc.At(sentAt),
		LatestStatus: &code,
	})
	if err != nil {
		// The upstream backend writes the moment of the last request in a
		// queue, so a failure of the write does not fail the delivery.
		return
	}
}

// nullableISOString renders a time that may be missing.
func nullableISOString(t pgtype.Timestamptz) any {
	if !t.Valid {
		return nil
	}
	return t.Time.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}

// nullableInt renders a number that may be missing.
func nullableInt(v *int32) any {
	if v == nil {
		return nil
	}
	return *v
}
