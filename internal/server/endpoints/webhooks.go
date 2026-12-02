/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/PaloMiku/miuno/internal/core/webhook"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the webhooks.
//
// Every endpoint of the domain names the errors of its own, so the identifiers
// are told apart by the endpoint they belong to.
const (
	errIDWebhookTooManyCreate = "87a9bb19-111e-4e37-81d3-a3e7426453b0"
	errIDWebhookNoSuchDelete  = "bae73e5a-5522-4965-ae19-3a8688e71d82"
	errIDWebhookNoSuchShow    = "50f614d9-3047-4f7e-90d8-ad6b2d5fb098"
	errIDWebhookNoSuchTest    = "0c52149c-e913-18f8-5dc7-74870bfe0cf9"
	errIDWebhookNoSuchUpdate  = "fb0fea69-da18-45b1-828d-bd4fd1612518"
)

// iWebhooksCreate records a new webhook of the account.
//
// The rules are the ones of the upstream i/webhooks/create endpoint: the
// account holds as many webhooks as its role allows.
func iWebhooksCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	name, ok := req.Params.String("name")
	if !ok || len(name) < 1 || len(name) > 100 {
		return nil, apierr.NewInvalidParam()
	}

	url, ok := req.Params.String("url")
	if !ok || len(url) < 1 || len(url) > 1024 {
		return nil, apierr.NewInvalidParam()
	}

	secret := ""
	if raw, present := req.Params["secret"]; present {
		value, ok := raw.(string)
		if !ok || len(value) > 1024 {
			return nil, apierr.NewInvalidParam()
		}
		secret = value
	}

	events, ok := stringArrayParam(req.Params, "on")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	for _, event := range events {
		if !webhook.IsEventType(event) {
			return nil, apierr.NewInvalidParam()
		}
	}

	service := req.Deps.Webhooks

	count, err := service.CountByUser(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	policies, err := req.Deps.Users.Policies(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if float64(count) >= policyNumber(policies, "webhookLimit") {
		return nil, newWebhookError("You cannot create webhook any more.", "TOO_MANY_WEBHOOKS", errIDWebhookTooManyCreate)
	}

	created, err := service.Create(ctx, me, webhook.CreateOptions{
		Name:   name,
		URL:    url,
		Secret: secret,
		On:     events,
	})
	if err != nil {
		return nil, err
	}

	return service.Pack(created), nil
}

// iWebhooksList lists the webhooks of the account.
//
// The rules are the ones of the upstream i/webhooks/list endpoint.
func iWebhooksList(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Webhooks

	webhooks, err := service.List(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	out := []any{}
	for i := range webhooks {
		out = append(out, service.Pack(&webhooks[i]))
	}
	return out, nil
}

// iWebhooksShow shows a webhook of the account.
//
// The rules are the ones of the upstream i/webhooks/show endpoint: a webhook of
// another account is not found at all.
func iWebhooksShow(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	webhookID, err := requiredIDParam(req.Params, "webhookId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Webhooks

	target, err := service.FindByID(ctx, webhookID, me.ID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newWebhookError("No such webhook.", "NO_SUCH_WEBHOOK", errIDWebhookNoSuchShow)
	}

	return service.Pack(target), nil
}

// iWebhooksUpdate changes a webhook of the account.
//
// The rules are the ones of the upstream i/webhooks/update endpoint: only the
// values the caller names are changed.
func iWebhooksUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	webhookID, err := requiredIDParam(req.Params, "webhookId")
	if err != nil {
		return nil, err
	}

	opts := webhook.UpdateOptions{}

	if raw, present := req.Params["name"]; present {
		value, ok := raw.(string)
		if !ok || len(value) < 1 || len(value) > 100 {
			return nil, apierr.NewInvalidParam()
		}
		opts.Name = &value
	}

	if raw, present := req.Params["url"]; present {
		value, ok := raw.(string)
		if !ok || len(value) < 1 || len(value) > 1024 {
			return nil, apierr.NewInvalidParam()
		}
		opts.URL = &value
	}

	if raw, present := req.Params["secret"]; present {
		// The upstream endpoint reads a secret that is null as an empty one.
		if raw == nil {
			empty := ""
			opts.Secret = &empty
		} else {
			value, ok := raw.(string)
			if !ok || len(value) > 1024 {
				return nil, apierr.NewInvalidParam()
			}
			opts.Secret = &value
		}
	}

	if _, present := req.Params["on"]; present {
		events, ok := stringArrayParam(req.Params, "on")
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		for _, event := range events {
			if !webhook.IsEventType(event) {
				return nil, apierr.NewInvalidParam()
			}
		}
		opts.On = events
		opts.OnGiven = true
	}

	if raw, present := req.Params["active"]; present {
		value, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		opts.Active = &value
	}

	service := req.Deps.Webhooks

	if err := service.Update(ctx, me, webhookID, opts); err != nil {
		if errors.Is(err, webhook.ErrNoSuchWebhook) {
			return nil, newWebhookError("No such webhook.", "NO_SUCH_WEBHOOK", errIDWebhookNoSuchUpdate)
		}
		return nil, err
	}

	return nil, nil
}

// iWebhooksDelete takes a webhook of the account away.
//
// The rules are the ones of the upstream i/webhooks/delete endpoint: a webhook
// of another account is not found at all.
func iWebhooksDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	webhookID, err := requiredIDParam(req.Params, "webhookId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Webhooks

	if err := service.Delete(ctx, me, webhookID); err != nil {
		if errors.Is(err, webhook.ErrNoSuchWebhook) {
			return nil, newWebhookError("No such webhook.", "NO_SUCH_WEBHOOK", errIDWebhookNoSuchDelete)
		}
		return nil, err
	}

	return nil, nil
}

// iWebhooksTest sends a test event to a webhook of the account.
//
// The rules are the ones of the upstream i/webhooks/test endpoint: the event
// holds dummy values, and the state of the webhook itself is ignored.
func iWebhooksTest(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	webhookID, err := requiredIDParam(req.Params, "webhookId")
	if err != nil {
		return nil, err
	}

	eventType, ok := req.Params.String("type")
	if !ok || !webhook.IsEventType(eventType) {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Webhooks

	target, err := service.FindByID(ctx, webhookID, me.ID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newWebhookError("No such webhook.", "NO_SUCH_WEBHOOK", errIDWebhookNoSuchTest)
	}

	// The upstream endpoint lets the caller send the test to another address
	// with another secret.
	if raw, present := req.Params["override"]; present && raw != nil {
		override, ok := raw.(map[string]any)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		if value, present := override["url"]; present {
			text, ok := value.(string)
			if !ok || len(text) < 1 || len(text) > 1024 {
				return nil, apierr.NewInvalidParam()
			}
			target.URL = text
		}
		if value, present := override["secret"]; present {
			text, ok := value.(string)
			if !ok || len(text) > 1024 {
				return nil, apierr.NewInvalidParam()
			}
			target.Secret = text
		}
	}

	// The upstream backend hands the request to a queue, so a webhook that
	// cannot be reached does not fail the call. The port sends the request
	// right away, so the failure is a notice in the log here as well, for the
	// caller of the endpoint would otherwise never learn that the test never
	// went out.
	if err := service.DeliverTest(ctx, target, eventType); err != nil {
		slog.Default().Warn("the test of a webhook was not delivered", "webhookId", target.ID, "event", eventType, "error", err)
	}

	return nil, nil
}

// newWebhookError renders an error of the endpoints of the webhooks.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newWebhookError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
