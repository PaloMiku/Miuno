/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"net/http"

	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/systemwebhook"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the webhooks of the system.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDAdminNoSuchSystemWebhook = "38dd1ffe-04b4-6ff5-d8ba-4e6a6ae22c9d"
	errIDAdminNoSuchWebhook       = "0c52149c-e913-18f8-5dc7-74870bfe0cf9"
)

// adminSystemWebhookCreate makes a webhook of the system.
//
// The rules are the ones of the upstream admin/system-webhook/create endpoint:
// only a moderator may call it, and only the token of the instance itself.
func adminSystemWebhookCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := readSystemWebhookCreateParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.SystemWebhooks

	created, err := service.Create(ctx, opts)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "createSystemWebhook", map[string]any{
		"systemWebhookId": created.ID,
		"webhook":         systemWebhookEntity(created),
	}); err != nil {
		return nil, err
	}

	return service.Pack(created), nil
}

// adminSystemWebhookList lists the webhooks of the system.
//
// The rules are the ones of the upstream admin/system-webhook/list endpoint.
func adminSystemWebhookList(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	opts, err := readSystemWebhookListParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.SystemWebhooks

	webhooks, err := service.List(ctx, opts)
	if err != nil {
		return nil, err
	}

	out := []any{}
	for i := range webhooks {
		out = append(out, service.Pack(&webhooks[i]))
	}
	return out, nil
}

// adminSystemWebhookShow shows one webhook of the system.
//
// The rules are the ones of the upstream admin/system-webhook/show endpoint: a
// webhook that is not there is refused with an error of the apierr.
func adminSystemWebhookShow(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	webhookID, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}

	service := req.Deps.SystemWebhooks

	target, err := service.FindByID(ctx, webhookID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, &apierr.APIError{
			Message:        "No such SystemWebhook.",
			Code:           "NO_SUCH_SYSTEM_WEBHOOK",
			ID:             errIDAdminNoSuchSystemWebhook,
			Kind:           apierr.KindServer,
			HTTPStatusCode: http.StatusNotFound,
		}
	}

	return service.Pack(target), nil
}

// adminSystemWebhookUpdate changes a webhook of the system.
//
// The rules are the ones of the upstream admin/system-webhook/update endpoint:
// every property of the webhook is written.
func adminSystemWebhookUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	webhookID, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}

	opts, err := readSystemWebhookUpdateParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.SystemWebhooks

	before, err := service.FindByID(ctx, webhookID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, &apierr.APIError{
			Message:        "No such SystemWebhook.",
			Code:           "NO_SUCH_SYSTEM_WEBHOOK",
			ID:             errIDAdminNoSuchSystemWebhook,
			Kind:           apierr.KindServer,
			HTTPStatusCode: http.StatusNotFound,
		}
	}

	after, err := service.Update(ctx, webhookID, opts)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "updateSystemWebhook", map[string]any{
		"systemWebhookId": webhookID,
		"before":          systemWebhookEntity(before),
		"after":           systemWebhookEntity(after),
	}); err != nil {
		return nil, err
	}

	return service.Pack(after), nil
}

// adminSystemWebhookDelete takes a webhook of the system away.
//
// The rules are the ones of the upstream admin/system-webhook/delete endpoint.
func adminSystemWebhookDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	webhookID, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}

	service := req.Deps.SystemWebhooks

	before, err := service.FindByID(ctx, webhookID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, &apierr.APIError{
			Message:        "No such SystemWebhook.",
			Code:           "NO_SUCH_SYSTEM_WEBHOOK",
			ID:             errIDAdminNoSuchSystemWebhook,
			Kind:           apierr.KindServer,
			HTTPStatusCode: http.StatusNotFound,
		}
	}

	if err := service.Delete(ctx, webhookID); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "deleteSystemWebhook", map[string]any{
		"systemWebhookId": webhookID,
		"webhook":         systemWebhookEntity(before),
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminSystemWebhookTest sends a test event to a webhook of the system.
//
// The rules are the ones of the upstream admin/system-webhook/test endpoint:
// the body of the event holds dummies, which are not in the database.
func adminSystemWebhookTest(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	webhookID, err := requiredIDParam(req.Params, "webhookId")
	if err != nil {
		return nil, err
	}

	eventType, err := requiredStringParam(req.Params, "type")
	if err != nil {
		return nil, err
	}
	if !systemwebhook.IsEventType(eventType) {
		return nil, apierr.NewInvalidParam()
	}

	override, err := readSystemWebhookOverrideParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.SystemWebhooks

	target, err := service.FindByID(ctx, webhookID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newAdminError("No such webhook.", "NO_SUCH_WEBHOOK", errIDAdminNoSuchWebhook)
	}

	// The upstream backend lets the caller change the address and the secret of
	// the webhook for the test alone.
	if override != nil {
		if url, ok := override["url"].(string); ok {
			target.URL = url
		}
		if secret, ok := override["secret"].(string); ok {
			target.Secret = secret
		}
	}

	if err := service.Deliver(ctx, target, eventType, systemWebhookTestContent(eventType)); err != nil {
		return nil, err
	}

	return nil, nil
}

// systemWebhookEntity renders a webhook of the system in the shape of the
// upstream entity, the way the log of the moderators holds it.
func systemWebhookEntity(w *sqlc.SystemWebhook) map[string]any {
	if w == nil {
		return nil
	}

	events := w.On
	if events == nil {
		events = []string{}
	}

	return map[string]any{
		"id":           w.ID,
		"isActive":     w.IsActive,
		"updatedAt":    isoTime(sqlc.Moment(w.UpdatedAt)),
		"latestSentAt": nullableISOOf(w.LatestSentAt),
		"latestStatus": nil,
		"name":         w.Name,
		"on":           events,
		"url":          w.URL,
		"secret":       w.Secret,
	}
}

// systemWebhookTestContent builds the body of a test event.
//
// The rules are the ones of the upstream WebhookTestService: the body holds
// dummies, which are not in the database.
func systemWebhookTestContent(eventType string) map[string]any {
	switch eventType {
	case "abuseReport", "abuseReportResolved":
		return map[string]any{
			"id":             "dummy-abuse-report1",
			"targetUserId":   "dummy-user-1",
			"targetUser":     nil,
			"targetUserHost": nil,
			"reporterId":     "dummy-user-2",
			"reporter":       nil,
			"reporterHost":   nil,
			"assigneeId":     nil,
			"assignee":       nil,
			"resolved":       eventType == "abuseReportResolved",
			"forwarded":      false,
			"comment":        "This is a dummy report for testing purposes.",
			"moderationNote": "foo",
			"resolvedAs":     nil,
		}
	case "userCreated":
		return map[string]any{
			"id":           "dummy-user-1",
			"name":         "DummyUser1",
			"username":     "dummy1",
			"host":         nil,
			"avatarUrl":    "",
			"isBot":        false,
			"isCat":        true,
			"onlineStatus": "active",
		}
	case "inactiveModeratorsWarning":
		return map[string]any{
			"remainingTime": map[string]any{
				"time":    100000,
				"asDays":  1,
				"asHours": 24,
			},
		}
	case "inactiveModeratorsInvitationOnlyChanged":
		return map[string]any{}
	default:
		return map[string]any{}
	}
}

// readSystemWebhookCreateParams reads the parameters of a webhook of the system
// to make.
//
// The rules are the ones of the upstream param definition of the
// admin/system-webhook/create endpoint.
func readSystemWebhookCreateParams(req *api.Request) (systemwebhook.CreateOptions, error) {
	var out systemwebhook.CreateOptions

	isActive, err := requiredBoolParam(req.Params, "isActive")
	if err != nil {
		return out, err
	}
	out.IsActive = isActive

	name, err := requiredStringParam(req.Params, "name")
	if err != nil {
		return out, err
	}
	if name == "" || len(name) > 255 {
		return out, apierr.NewInvalidParam()
	}
	out.Name = name

	events, err := readSystemWebhookEventsParams(req)
	if err != nil {
		return out, err
	}
	out.On = events

	url, err := requiredStringParam(req.Params, "url")
	if err != nil {
		return out, err
	}
	if url == "" || len(url) > 1024 {
		return out, apierr.NewInvalidParam()
	}
	out.URL = url

	// The upstream backend lets the secret be left out, and it is empty then.
	if raw, present := req.Params["secret"]; present {
		secret, ok := raw.(string)
		if !ok || len(secret) > 1024 {
			return out, apierr.NewInvalidParam()
		}
		out.Secret = secret
	}

	return out, nil
}

// readSystemWebhookUpdateParams reads the parameters of a change of a webhook
// of the system.
//
// The rules are the ones of the upstream param definition of the
// admin/system-webhook/update endpoint.
func readSystemWebhookUpdateParams(req *api.Request) (systemwebhook.UpdateOptions, error) {
	var out systemwebhook.UpdateOptions

	isActive, err := requiredBoolParam(req.Params, "isActive")
	if err != nil {
		return out, err
	}
	out.IsActive = isActive

	name, err := requiredStringParam(req.Params, "name")
	if err != nil {
		return out, err
	}
	if name == "" || len(name) > 255 {
		return out, apierr.NewInvalidParam()
	}
	out.Name = name

	events, err := readSystemWebhookEventsParams(req)
	if err != nil {
		return out, err
	}
	out.On = events

	url, err := requiredStringParam(req.Params, "url")
	if err != nil {
		return out, err
	}
	if url == "" || len(url) > 1024 {
		return out, apierr.NewInvalidParam()
	}
	out.URL = url

	// The upstream backend lets the secret be left out, and it is empty then.
	if raw, present := req.Params["secret"]; present {
		secret, ok := raw.(string)
		if !ok || len(secret) > 1024 {
			return out, apierr.NewInvalidParam()
		}
		out.Secret = secret
	}

	return out, nil
}

// readSystemWebhookListParams reads the parameters of a list of the webhooks of
// the system.
//
// The rules are the ones of the upstream param definition of the
// admin/system-webhook/list endpoint.
func readSystemWebhookListParams(req *api.Request) (systemwebhook.ListOptions, error) {
	var out systemwebhook.ListOptions

	isActive, err := boolParam(req.Params, "isActive")
	if err != nil {
		return out, err
	}
	out.IsActive = isActive

	events, err := readSystemWebhookEventsParams(req)
	if err != nil {
		return out, err
	}
	out.On = events

	return out, nil
}

// readSystemWebhookEventsParams reads the events that a webhook of the system
// listens to.
//
// The rules are the ones of the upstream param definitions: the events must be
// the events of the upstream backend.
func readSystemWebhookEventsParams(req *api.Request) ([]string, error) {
	raw, present := req.Params["on"]
	if !present {
		return nil, nil
	}

	values, ok := raw.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	out := make([]string, 0, len(values))
	for _, value := range values {
		event, ok := value.(string)
		if !ok || !systemwebhook.IsEventType(event) {
			return nil, apierr.NewInvalidParam()
		}
		out = append(out, event)
	}
	return out, nil
}

// readSystemWebhookOverrideParams reads the changes that the caller makes to a
// webhook of the system for a test alone.
//
// The rules are the ones of the upstream param definition of the
// admin/system-webhook/test endpoint.
func readSystemWebhookOverrideParams(req *api.Request) (map[string]any, error) {
	raw, present := req.Params["override"]
	if !present || raw == nil {
		return nil, nil
	}

	override, ok := raw.(map[string]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	for _, name := range []string{"url", "secret"} {
		value, present := override[name]
		if !present {
			continue
		}
		text, ok := value.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		override[name] = text
	}

	return override, nil
}
