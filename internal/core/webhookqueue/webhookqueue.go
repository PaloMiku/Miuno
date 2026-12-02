/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package webhookqueue carries out the jobs of the instance that deliver the
// events of the webhooks of it.
//
// The upstream backend puts the deliveries of the webhooks of the accounts
// and of the webhooks of the instance into two queues of their own, and it
// carries them out with the workers of them. The port puts them into the
// same queues, and it carries them out with the same workers.
//
// The rules are the ones of the upstream UserWebhookDeliverProcessorService
// and of the upstream SystemWebhookDeliverProcessorService
// (packages/backend/src/queue/processors/).
package webhookqueue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/netguard"
)

// The names of the queues of the deliveries of the webhooks.
//
// The names are the names of the upstream backend, so that the queues of the
// two of them may be read by the same tools.
const (
	// QueueUser holds the deliveries of the webhooks of the accounts.
	QueueUser = "userWebhookDeliver"

	// QueueSystem holds the deliveries of the webhooks of the instance.
	QueueSystem = "systemWebhookDeliver"
)

// deliveryTimeout is the time that the client of the HTTP waits for the
// answer of the webhook.
const deliveryTimeout = 30 * time.Second

// jobData is the work of the job of the delivery of a webhook.
//
// The rules are the ones of the upstream UserWebhookDeliverJobData and of
// the upstream SystemWebhookDeliverJobData.
type jobData struct {
	// Type is the kind of the event.
	Type string `json:"type"`
	// Content holds the body of the event.
	Content map[string]any `json:"content"`
	// WebhookID is the identifier of the webhook.
	WebhookID string `json:"webhookId"`
	// UserID is the identifier of the account the webhook belongs to, and
	// it is empty for the webhooks of the instance.
	UserID string `json:"userId"`
	// To is the address of the webhook.
	To string `json:"to"`
	// Secret is the secret of the webhook.
	Secret string `json:"secret"`
	// CreatedAt is the moment of the event in milliseconds.
	CreatedAt int64 `json:"createdAt"`
	// EventID is the identifier of the event.
	EventID string `json:"eventId"`
}

// Processor carries out the jobs of the queues of the deliveries of the
// webhooks.
type Processor struct {
	// Pool is the pool of the database of the instance.
	Pool *db.Pool

	// Queries are the queries of the compiler of the queries.
	Queries *sqlc.Queries

	// Config is the configuration of the instance.
	Config *config.Config
}

// Handle carries out one job of the queue of the deliveries of the webhooks.
//
// The rules are the ones of the upstream workers of those queues: they carry
// out the jobs that they know and they refuse the ones that they do not
// know.
func (p *Processor) Handle(ctx context.Context, job *queue.Job) (string, error) {
	if p.Pool == nil {
		return "", fmt.Errorf("webhookqueue: the database of the instance is missing")
	}

	var data jobData
	if err := json.Unmarshal(job.Data, &data); err != nil {
		return "", fmt.Errorf("webhookqueue: read the work of the job: %w", err)
	}

	if data.To == "" {
		return "", fmt.Errorf("webhookqueue: the job names no webhook")
	}

	if err := p.deliver(ctx, data); err != nil {
		return "", err
	}
	return "ok", nil
}

// deliver sends the event of the job to the webhook of it.
//
// The rules are the ones of the upstream processors of the queues of the
// deliveries of the webhooks: the request is a post that holds the event,
// and it names the instance, the webhook and the secret of the webhook.
func (p *Processor) deliver(ctx context.Context, data jobData) error {
	payload := map[string]any{
		"type": data.Type,
		"body": data.Content,
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("webhookqueue: encode the event: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, data.To, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("webhookqueue: build the request: %w", err)
	}
	req.Header.Set("User-Agent", "Misskey-Hooks")
	req.Header.Set("X-Misskey-Host", p.Config.Host)
	req.Header.Set("X-Misskey-Hook-Id", data.WebhookID)
	req.Header.Set("X-Misskey-Hook-Secret", data.Secret)
	req.Header.Set("Content-Type", "application/json")

	// The address of the webhook is written by the account, so the request
	// is sent through the guard of the private networks, the way the
	// delivery of an event without a queue is.
	allowed := []string{}
	if p.Config != nil {
		allowed = p.Config.AllowedPrivateNetworks
	}
	client := &http.Client{
		Timeout: deliveryTimeout,
		Transport: &http.Transport{
			DialContext: netguard.New(allowed).DialContext,
		},
	}
	res, err := client.Do(req)
	if err != nil {
		// The moment of the failed request is recorded as well, so that the
		// account sees when its webhook was last tried.
		p.recordDelivery(ctx, data, 1)
		// The error of the transport names the address of the webhook, and
		// the address is a secret of the account: the log keeps the reason
		// rather than the address.
		return fmt.Errorf("webhookqueue: send the event: %w", withoutURL(err))
	}
	defer res.Body.Close()
	// The body of the answer is of no use, but it has to be read, so that
	// the connection may be reused.
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))

	p.recordDelivery(ctx, data, res.StatusCode)

	// The upstream backend takes any answer as a delivery, so a status that
	// is not a success is a notice rather than a failure of the job, and the
	// job is not tried again.
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		slog.Default().Warn("a webhook answered with a status that is not a success", "webhookId", data.WebhookID, "event", data.Type, "status", res.StatusCode)
	}

	return nil
}

// withoutURL takes the address of the webhook out of the error of a request.
//
// The error of the transport wraps the request and the request names the
// address, which is a secret of the account that wrote the webhook.
func withoutURL(err error) error {
	var failed *url.Error
	if errors.As(err, &failed) {
		return failed.Err
	}
	return err
}

// recordDelivery writes the moment of the last request and its status to the
// webhook of the job.
//
// The rules are the ones of the upstream processors of the queues of the
// deliveries of the webhooks.
func (p *Processor) recordDelivery(ctx context.Context, data jobData, status int) {
	sentAt := sqlc.At(time.Now())
	code := int32(status)

	if data.UserID == "" {
		if err := p.Queries.SystemWebhookRecordDelivery(ctx, sqlc.SystemWebhookRecordDeliveryParams{
			ID:           data.WebhookID,
			LatestSentAt: sentAt,
			LatestStatus: &code,
		}); err != nil {
			// The delivery went out whatever the record makes of itself, so
			// the loss of the record is a notice in the log rather than a
			// failure of the delivery.
			slog.Default().Warn("the delivery of a webhook was not recorded", "webhookId", data.WebhookID, "error", err)
		}
		return
	}
	if err := p.Queries.WebhookRecordDelivery(ctx, sqlc.WebhookRecordDeliveryParams{
		ID:           data.WebhookID,
		LatestSentAt: sentAt,
		LatestStatus: &code,
	}); err != nil {
		slog.Default().Warn("the delivery of a webhook was not recorded", "webhookId", data.WebhookID, "error", err)
	}
}
