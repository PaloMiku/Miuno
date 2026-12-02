/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"encoding/json"
	"regexp"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The identifiers of the errors of the registry endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchKeyGet       = "ac3ed68a-62f0-422b-a7bc-d5e09e8f6a6a"
	errIDNoSuchKeyGetDetail = "97a1e8e7-c0f7-47d2-957a-92e61256e01a"
	errIDNoSuchKeyRemove    = "1fac4e8a-a6cd-4e39-a4a5-3a7e11f1b019"
)

// scopePattern matches a part of a scope.
//
// The upstream backend asks for the parts of a scope to hold nothing but
// letters, numbers and underscores.
var scopePattern = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

// registryGet answers with the value of one item of the registry.
func registryGet(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	key, err := registryKey(req.Params)
	if err != nil {
		return nil, err
	}
	scope, err := registryScope(req.Params)
	if err != nil {
		return nil, err
	}
	domain, err := registryDomain(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.RegistrySettings

	item, err := service.Item(ctx, me.ID, domain, scope, key)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, newRegistryError("No such key.", "NO_SUCH_KEY", errIDNoSuchKeyGet)
	}

	var value any
	if err := json.Unmarshal(item.Value, &value); err != nil {
		return nil, err
	}
	return value, nil
}

// registryGetAll answers with every item of a scope of the registry.
func registryGetAll(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	scope, err := registryScope(req.Params)
	if err != nil {
		return nil, err
	}
	domain, err := registryDomain(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.RegistrySettings

	items, err := service.Items(ctx, me.ID, domain, scope)
	if err != nil {
		return nil, err
	}

	out := map[string]any{}
	for _, item := range items {
		var value any
		if err := json.Unmarshal(item.Value, &value); err != nil {
			return nil, err
		}
		out[item.Key] = value
	}
	return out, nil
}

// registryGetDetail answers with one item of the registry and the moment it
// was written the last time.
func registryGetDetail(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	key, err := registryKey(req.Params)
	if err != nil {
		return nil, err
	}
	scope, err := registryScope(req.Params)
	if err != nil {
		return nil, err
	}
	domain, err := registryDomain(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.RegistrySettings

	item, err := service.Item(ctx, me.ID, domain, scope, key)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, newRegistryError("No such key.", "NO_SUCH_KEY", errIDNoSuchKeyGetDetail)
	}

	var value any
	if err := json.Unmarshal(item.Value, &value); err != nil {
		return nil, err
	}

	return map[string]any{
		"updatedAt": sqlc.Moment(item.UpdatedAt).UTC().Format("2006-01-02T15:04:05.000Z"),
		"value":     value,
	}, nil
}

// registryKeys answers with the keys of every item of a scope of the
// registry.
func registryKeys(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	scope, err := registryScope(req.Params)
	if err != nil {
		return nil, err
	}
	domain, err := registryDomain(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.RegistrySettings

	keys, err := service.Keys(ctx, me.ID, domain, scope)
	if err != nil {
		return nil, err
	}
	return keys, nil
}

// registryKeysWithType answers with the keys of every item of a scope of the
// registry and the kind of its value.
func registryKeysWithType(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	scope, err := registryScope(req.Params)
	if err != nil {
		return nil, err
	}
	domain, err := registryDomain(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.RegistrySettings

	items, err := service.Items(ctx, me.ID, domain, scope)
	if err != nil {
		return nil, err
	}

	out := map[string]any{}
	for _, item := range items {
		out[item.Key] = registryValueType(item.Value)
	}
	return out, nil
}

// registryRemove deletes one item of the registry.
func registryRemove(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	key, err := registryKey(req.Params)
	if err != nil {
		return nil, err
	}
	scope, err := registryScope(req.Params)
	if err != nil {
		return nil, err
	}
	domain, err := registryDomain(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.RegistrySettings

	if err := service.Remove(ctx, me.ID, domain, scope, key); err != nil {
		return nil, err
	}
	return nil, nil
}

// registryScopesWithDomain answers with the scopes of the registry of the
// caller, grouped by their domain.
func registryScopesWithDomain(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.RegistrySettings

	scopes, err := service.ScopesAndDomains(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	return scopes, nil
}

// registrySet writes one item of the registry.
func registrySet(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	key, err := registryKey(req.Params)
	if err != nil {
		return nil, err
	}
	scope, err := registryScope(req.Params)
	if err != nil {
		return nil, err
	}
	domain, err := registryDomain(req)
	if err != nil {
		return nil, err
	}

	raw, present := req.Params["value"]
	if !present {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.RegistrySettings

	if err := service.Set(ctx, me.ID, domain, scope, key, raw); err != nil {
		return nil, err
	}

	// The upstream implementation tells the caller that its registry
	// changed, unless the item belongs to an application.
	if domain == nil {
		publishRegistryUpdated(me.ID, scope, key, raw)
	}

	return nil, nil
}

// registryKey reads the key of an item of the registry.
func registryKey(params api.Params) (string, error) {
	value, ok := params.String("key")
	if !ok {
		return "", apierr.NewInvalidParam()
	}
	return value, nil
}

// registryScope reads the scope of an item of the registry.
//
// The upstream backend gives the scope the default of an empty list, so that
// a client that sends no scope at all reaches the items without a scope.
func registryScope(params api.Params) ([]string, error) {
	raw, present := params["scope"]
	if !present || raw == nil {
		return []string{}, nil
	}

	list, ok := raw.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	out := make([]string, 0, len(list))
	for _, item := range list {
		part, ok := item.(string)
		if !ok || !scopePattern.MatchString(part) {
			return nil, apierr.NewInvalidParam()
		}
		out = append(out, part)
	}
	return out, nil
}

// registryDomain returns the domain of the items of the registry of the
// caller.
//
// The upstream implementation uses the identifier of the access token of the
// caller when the caller used one, and the domain the client sent otherwise.
func registryDomain(req *api.Request) (*string, error) {
	if req.User != nil && req.User.AccessTokenID != "" {
		id := req.User.AccessTokenID
		return &id, nil
	}

	raw, present := req.Params["domain"]
	if !present || raw == nil {
		return nil, nil
	}
	domain, ok := raw.(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	return &domain, nil
}

// registryValueType names the kind of the value of an item of the registry.
//
// The rules are the ones of the upstream i/registry/keys-with-type endpoint.
func registryValueType(raw []byte) any {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil
	}
	switch value.(type) {
	case nil:
		return "null"
	case []any:
		return "array"
	case float64:
		return "number"
	case string:
		return "string"
	case bool:
		return "boolean"
	case map[string]any:
		return "object"
	}
	return nil
}

// newRegistryError renders an error of the registry endpoints.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newRegistryError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: 400,
	}
}

// publishRegistryUpdated tells a user that its registry changed.
func publishRegistryUpdated(userID string, scope []string, key string, value any) {
	stream.Default.Publish(stream.Event{
		Type: "mainStream",
		Body: stream.MainStreamEvent{
			UserID: userID,
			Type:   "registryUpdated",
			Body: map[string]any{
				"scope": scope,
				"key":   key,
				"value": value,
			},
		},
	})
}
