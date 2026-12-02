/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package webhook reads and writes the webhooks of an account.
//
// The rules are the ones of the upstream webhooks of an account
// (packages/backend/src/server/api/endpoints/i/webhooks) and of the upstream
// UserWebhookService.
package webhook

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/webhookqueue"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The errors of the domain of the webhooks.
var (
	// ErrNoSuchWebhook is returned when there is no such webhook.
	ErrNoSuchWebhook = errors.New("webhook: no such webhook")
	// ErrTooManyWebhooks is returned when the account holds as many webhooks
	// as its role allows.
	ErrTooManyWebhooks = errors.New("webhook: the account holds too many webhooks")
)

// EventTypes lists the events a webhook may ask for.
//
// The list is the one of the upstream Webhook model
// (packages/backend/src/models/Webhook.ts).
var EventTypes = []string{
	"mention",
	"unfollow",
	"follow",
	"followed",
	"note",
	"reply",
	"renote",
	"reaction",
	"channelThreadStatus",
	"channelThreadAnswer",
}

// IsEventType reports whether the name is the name of an event a webhook may
// ask for.
func IsEventType(name string) bool {
	for _, event := range EventTypes {
		if event == name {
			return true
		}
	}
	return false
}

// Service reads and writes the webhooks of an account.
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

// CreateOptions holds the values of a new webhook.
type CreateOptions struct {
	// Name is the name of the webhook.
	Name string
	// URL is the address the events are sent to.
	URL string
	// Secret is the secret the requests of the webhook are signed with.
	Secret string
	// On lists the events the webhook asks for.
	On []string
}

// Create records a new webhook.
//
// The rules are the ones of the upstream i/webhooks/create endpoint.
func (s *Service) Create(ctx context.Context, me *sqlc.User, opts CreateOptions) (*sqlc.Webhook, error) {
	created := &sqlc.Webhook{
		ID:     mid.AID(time.Now()),
		UserID: me.ID,
		Name:   opts.Name,
		On:     opts.On,
		URL:    opts.URL,
		Secret: opts.Secret,
		Active: true,
	}

	if created.On == nil {
		created.On = []string{}
	}

	err := s.queries.WebhookCreate(ctx, sqlc.WebhookCreateParams{
		ID:     created.ID,
		UserID: created.UserID,
		Name:   created.Name,
		On:     created.On,
		URL:    created.URL,
		Secret: created.Secret,
		Active: created.Active,
	})
	if err != nil {
		return nil, fmt.Errorf("webhook: write the webhook: %w", err)
	}

	return created, nil
}

// UpdateOptions holds the values of a webhook that may change.
//
// A field of the options that holds no value is left as it is, which is what
// the upstream implementation does for the change of a webhook.
type UpdateOptions struct {
	// Name is the name of the webhook.
	Name *string
	// URL is the address the events are sent to.
	URL *string
	// Secret is the secret the requests of the webhook are signed with.
	Secret *string
	// On lists the events the webhook asks for.
	On []string
	// OnGiven tells that the events of the webhook hold a value.
	OnGiven bool
	// Active tells whether the events are sent to the webhook.
	Active *bool
}

// Update changes a webhook of the account.
//
// The rules are the ones of the upstream i/webhooks/update endpoint: only the
// values the caller names are changed.
func (s *Service) Update(ctx context.Context, me *sqlc.User, webhookID string, opts UpdateOptions) error {
	webhook, err := s.FindByID(ctx, webhookID, me.ID)
	if err != nil {
		return err
	}
	if webhook == nil {
		return ErrNoSuchWebhook
	}

	params := sqlc.WebhookUpdateParams{
		ID:      webhook.ID,
		Name:    opts.Name,
		URL:     opts.URL,
		Secret:  opts.Secret,
		OnGiven: opts.OnGiven,
		On:      opts.On,
		Active:  opts.Active,
	}

	if params.Name == nil && params.URL == nil && params.Secret == nil &&
		!params.OnGiven && params.Active == nil {
		return nil
	}

	if err := s.queries.WebhookUpdate(ctx, params); err != nil {
		return fmt.Errorf("webhook: change the webhook: %w", err)
	}

	return nil
}

// Delete takes a webhook away.
//
// The rules are the ones of the upstream i/webhooks/delete endpoint: a webhook
// of another account is not found at all.
func (s *Service) Delete(ctx context.Context, me *sqlc.User, webhookID string) error {
	webhook, err := s.FindByID(ctx, webhookID, me.ID)
	if err != nil {
		return err
	}
	if webhook == nil {
		return ErrNoSuchWebhook
	}

	if err := s.queries.WebhookDelete(ctx, webhook.ID); err != nil {
		return fmt.Errorf("webhook: delete the webhook: %w", err)
	}
	return nil
}

// CountByUser tells how many webhooks an account holds.
func (s *Service) CountByUser(ctx context.Context, userID string) (int, error) {
	count, err := s.queries.WebhookCountByUser(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("webhook: count the webhooks: %w", err)
	}
	return int(count), nil
}

// FindByID returns the webhook with the given identifier that belongs to the
// account.
//
// It returns nil when there is no such webhook.
func (s *Service) FindByID(ctx context.Context, id, userID string) (*sqlc.Webhook, error) {
	row, err := s.queries.WebhookOf(ctx, sqlc.WebhookOfParams{
		ID:     id,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("webhook: look up the webhook: %w", err)
	}
	return &row, nil
}

// List returns the webhooks of the account.
func (s *Service) List(ctx context.Context, userID string) ([]sqlc.Webhook, error) {
	rows, err := s.queries.WebhookList(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("webhook: read the webhooks: %w", err)
	}

	return rows, nil
}

// deliverAttempts is the number of the attempts a delivery of a webhook may
// make before the queue gives up on it. The value is the one of the upstream
// QueueService, which answers with it when the caller names none
// (packages/backend/src/core/QueueService.ts: userWebhookDeliver).
const deliverAttempts = 4

// enqueue puts the request of a webhook into the queue of the deliveries of
// the webhooks of the accounts.
//
// The rules are the ones of the upstream userWebhookDeliver of the service
// `QueueService`.
func (s *Service) enqueue(ctx context.Context, backend queue.Backend, hook *sqlc.Webhook, eventType string, content map[string]any) error {
	eventID, err := queue.NewEventID()
	if err != nil {
		return fmt.Errorf("webhook: name the event of the delivery: %w", err)
	}

	data := map[string]any{
		"type":      eventType,
		"content":   content,
		"webhookId": hook.ID,
		"userId":    hook.UserID,
		"to":        hook.URL,
		"secret":    hook.Secret,
		"createdAt": time.Now().UnixMilli(),
		"eventId":   eventID,
	}

	if _, err := backend.Add(ctx, webhookqueue.QueueUser, hook.ID, data, queue.Options{Attempts: deliverAttempts}); err != nil {
		return fmt.Errorf("webhook: put the delivery into the queue: %w", err)
	}
	return nil
}

// listens reports whether a webhook listens to an event.
func listens(on []string, eventType string) bool {
	for _, name := range on {
		if name == eventType {
			return true
		}
	}
	return false
}

// Pack renders a webhook in the packed form that the API returns.
//
// The rules are the ones of the upstream i/webhooks endpoints.
func (s *Service) Pack(webhook *sqlc.Webhook) map[string]any {
	out := map[string]any{
		"id":     webhook.ID,
		"userId": webhook.UserID,
		"name":   webhook.Name,
		"on":     webhook.On,
		"url":    webhook.URL,
		"secret": webhook.Secret,
		"active": webhook.Active,
	}

	// The upstream implementation leaves the moment of the last request and
	// its status out of the answer when the webhook holds none.
	if sqlc.HasMoment(webhook.LatestSentAt) {
		out["latestSentAt"] = sqlc.Moment(webhook.LatestSentAt).UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
	} else {
		out["latestSentAt"] = nil
	}
	if webhook.LatestStatus != nil {
		out["latestStatus"] = *webhook.LatestStatus
	} else {
		out["latestStatus"] = nil
	}

	return out
}
