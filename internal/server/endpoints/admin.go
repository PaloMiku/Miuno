/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// loggerOf returns the logger of the backend, named with the identifier of
// the request when the instance gave the request one, so that a notice a
// handler writes can be told apart from the ones of the other requests and
// found beside the log line of its own request.
//
// The endpoints that do their work in the background write the notices of it
// to the logger, the way the upstream backend writes them to the log of the
// queues.
func loggerOf(req *api.Request) *slog.Logger {
	logger := slog.Default()
	if req.Deps != nil && req.Deps.Logger != nil {
		logger = req.Deps.Logger
	}
	if req.RequestID != "" {
		return logger.With("requestId", req.RequestID)
	}
	return logger
}

// requireModerator returns the authenticated caller of a request when it holds
// the moderator privilege.
//
// The rules are the ones of the upstream ApiCallService: a caller without a
// credential is refused with the missing credential error, and a caller
// without the privilege is refused with the role permission error.
func requireModerator(ctx context.Context, req *api.Request) (*sqlc.User, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	moderator, err := req.Deps.Users.IsModerator(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if !moderator {
		return nil, apierr.NewRequiredPrivilege()
	}

	return me, nil
}

// requireAdministrator returns the authenticated caller of a request when it
// holds the administrator privilege.
//
// The rules are the ones of the upstream ApiCallService.
func requireAdministrator(ctx context.Context, req *api.Request) (*sqlc.User, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	administrator, err := req.Deps.Users.IsAdministrator(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if !administrator {
		return nil, apierr.NewAdminRolePermissionDenied()
	}

	return me, nil
}

// optional is the value of a parameter a client may send or leave out.
//
// The upstream endpoints keep the three states apart: a parameter that was not
// sent leaves the value alone, a parameter that was sent as null clears the
// value, and a parameter that was sent with a value changes it.
type optional struct {
	// Set reports whether the client sent the parameter.
	Set bool
	// Null reports whether the client sent null.
	Null bool
	// Value holds the value the client sent.
	Value any
}

// requiredStringParam reads a parameter that holds a string.
func requiredStringParam(params api.Params, name string) (string, error) {
	raw, present := params[name]
	if !present {
		return "", apierr.NewInvalidParam()
	}
	value, ok := raw.(string)
	if !ok {
		return "", apierr.NewInvalidParam()
	}
	return value, nil
}

// nullableStringParam reads a parameter that holds a string or null.
//
// A parameter that is not there is read as null, the way the upstream
// endpoints read a parameter that they require but that may be null.
func nullableStringParam(params api.Params, name string) (*string, error) {
	raw, present := params[name]
	if !present || raw == nil {
		return nil, nil
	}
	value, ok := raw.(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	return &value, nil
}

// requiredIntParam reads a parameter that holds a number.
func requiredIntParam(params api.Params, name string) (int, error) {
	raw, present := params[name]
	if !present {
		return 0, apierr.NewInvalidParam()
	}
	value, ok := raw.(float64)
	if !ok {
		return 0, apierr.NewInvalidParam()
	}
	return int(value), nil
}

// requiredObjectParam reads a parameter that holds a document.
func requiredObjectParam(params api.Params, name string) (map[string]any, error) {
	raw, present := params[name]
	if !present {
		return nil, apierr.NewInvalidParam()
	}
	value, ok := raw.(map[string]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	return value, nil
}

// optionalTextParam reads a parameter that may hold a string.
func optionalTextParam(params api.Params, name string) (optional, error) {
	raw, present := params[name]
	if !present {
		return optional{}, nil
	}
	if raw == nil {
		return optional{Set: true, Null: true}, nil
	}
	value, ok := raw.(string)
	if !ok {
		return optional{}, apierr.NewInvalidParam()
	}
	return optional{Set: true, Value: value}, nil
}

// optionalFlagParam reads a parameter that may hold a boolean.
func optionalFlagParam(params api.Params, name string) (optional, error) {
	raw, present := params[name]
	if !present {
		return optional{}, nil
	}
	// A parameter that the upstream schema names nullable arrives as null
	// when the client clears it, and null is a value the caller sent rather
	// than one it left out.
	if raw == nil {
		return optional{Set: true, Null: true}, nil
	}
	value, ok := raw.(bool)
	if !ok {
		return optional{}, apierr.NewInvalidParam()
	}
	return optional{Set: true, Value: value}, nil
}

// optionalNumberParam reads a parameter that may hold a number.
func optionalNumberParam(params api.Params, name string) (optional, error) {
	raw, present := params[name]
	if !present {
		return optional{}, nil
	}
	// A parameter that the upstream schema names nullable arrives as null
	// when the client clears it, and null is a value the caller sent rather
	// than one it left out.
	if raw == nil {
		return optional{Set: true, Null: true}, nil
	}
	value, ok := raw.(float64)
	if !ok {
		return optional{}, apierr.NewInvalidParam()
	}
	return optional{Set: true, Value: int(value)}, nil
}

// optionalDocumentParam reads a parameter that may hold a document.
func optionalDocumentParam(params api.Params, name string) (optional, error) {
	raw, present := params[name]
	if !present {
		return optional{}, nil
	}
	value, ok := raw.(map[string]any)
	if !ok {
		return optional{}, apierr.NewInvalidParam()
	}
	return optional{Set: true, Value: value}, nil
}

// isoTime renders a time the way the JavaScript toISOString does.
func isoTime(t time.Time) string {
	return t.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}

// newAdminError renders an error of the endpoints of the administration.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newAdminError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
