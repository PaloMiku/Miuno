/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/PaloMiku/miuno/internal/core/ai"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// registerAdminAI adds the endpoints that configure the AI providers and the
// AI features of the instance.
func registerAdminAI(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "admin/ai/providers",
		Tags:              []string{"admin", "ai"},
		Native:            api.NativeRoute{Method: http.MethodGet, Path: "/admin/ai/providers"},
		RequireCredential: true,
		RequireAdmin:      true,
		Secure:            true,
		AppPermission:     "read:admin:meta",
		AllowGet:          true,
		Description:       "List the configured AI providers without exposing their keys.",
		Response:          api.JSON(api.ArrayOf(aiProviderSchema())),
		Handler:           adminAIProviders,
	})
	r.Register(api.Spec{
		Name:              "admin/ai/providers/create",
		Tags:              []string{"admin", "ai"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/ai/providers"},
		RequireCredential: true,
		RequireAdmin:      true,
		Secure:            true,
		AppPermission:     "write:admin:meta",
		Description:       "Add an OpenAI-compatible AI provider.",
		Response:          api.JSON(aiProviderSchema()),
		Handler:           adminAIProviderCreate,
	})
	r.Register(api.Spec{
		Name:              "admin/ai/providers/update",
		Tags:              []string{"admin", "ai"},
		Native:            api.NativeRoute{Method: http.MethodPatch, Path: "/admin/ai/providers/{providerId}"},
		RequireCredential: true,
		RequireAdmin:      true,
		Secure:            true,
		AppPermission:     "write:admin:meta",
		Description:       "Change the name, address or key of an AI provider.",
		Response:          api.JSON(aiProviderSchema()),
		Handler:           adminAIProviderUpdate,
	})
	r.Register(api.Spec{
		Name:              "admin/ai/providers/delete",
		Tags:              []string{"admin", "ai"},
		Native:            api.NativeRoute{Method: http.MethodDelete, Path: "/admin/ai/providers/{providerId}"},
		RequireCredential: true,
		RequireAdmin:      true,
		Secure:            true,
		AppPermission:     "write:admin:meta",
		Description:       "Remove an AI provider and the routes that name it.",
		Response:          api.JSON(api.Object(map[string]api.Schema{"deleted": api.Boolean()}, "deleted")),
		Handler:           adminAIProviderDelete,
	})
	r.Register(api.Spec{
		Name:              "admin/ai/providers/test",
		Tags:              []string{"admin", "ai"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/ai/providers/{providerId}/test"},
		RequireCredential: true,
		RequireAdmin:      true,
		Secure:            true,
		AppPermission:     "write:admin:meta",
		Description:       "Ask the models endpoint of an AI provider.",
		Response: api.JSON(api.Object(map[string]api.Schema{
			"ok":    api.Boolean(),
			"error": api.String(),
		}, "ok")),
		Handler: adminAIProviderTest,
	})
	r.Register(api.Spec{
		Name:              "admin/ai/features",
		Tags:              []string{"admin", "ai"},
		Native:            api.NativeRoute{Method: http.MethodGet, Path: "/admin/ai/features"},
		RequireCredential: true,
		RequireAdmin:      true,
		Secure:            true,
		AppPermission:     "read:admin:meta",
		AllowGet:          true,
		Description:       "Show the AI features with their settings and fallback routes.",
		Response:          api.JSON(api.ArrayOf(aiFeatureSchema())),
		Handler:           adminAIFeatures,
	})
	r.Register(api.Spec{
		Name:              "admin/ai/features/update",
		Tags:              []string{"admin", "ai"},
		Native:            api.NativeRoute{Method: http.MethodPut, Path: "/admin/ai/features/{feature}"},
		RequireCredential: true,
		RequireAdmin:      true,
		Secure:            true,
		AppPermission:     "write:admin:meta",
		Description:       "Change the settings and the fallback routes of an AI feature.",
		Response:          api.JSON(aiFeatureSchema()),
		Handler:           adminAIFeatureUpdate,
	})
}

func aiProviderSchema() api.Schema {
	return api.Object(map[string]api.Schema{
		"id":        api.String().WithFormat("id"),
		"name":      api.String(),
		"baseUrl":   api.String(),
		"hasApiKey": api.Boolean(),
		"createdAt": api.String().WithFormat("date-time"),
		"updatedAt": api.String().WithFormat("date-time"),
	}, "id", "name", "baseUrl", "hasApiKey", "createdAt", "updatedAt")
}

func aiFeatureSchema() api.Schema {
	return api.Object(map[string]api.Schema{
		"feature":       api.String().WithEnum("translate", "summary"),
		"enabled":       api.Boolean(),
		"limitPerHour":  api.Integer(),
		"maxInputChars": api.Integer(),
		"routes": api.ArrayOf(api.Object(map[string]api.Schema{
			"providerId": api.String(),
			"model":      api.String(),
		}, "providerId", "model")),
	}, "feature", "enabled", "limitPerHour", "maxInputChars", "routes")
}

func packAIProvider(provider sqlc.AiProvider) map[string]any {
	return map[string]any{
		"id":        provider.ID,
		"name":      provider.Name,
		"baseUrl":   provider.BaseURL,
		"hasApiKey": provider.APIKey != "",
		"createdAt": provider.CreatedAt.Time.UTC().Format(time.RFC3339Nano),
		"updatedAt": provider.UpdatedAt.Time.UTC().Format(time.RFC3339Nano),
	}
}

func packAIFeature(info ai.FeatureInfo) map[string]any {
	routes := make([]any, 0, len(info.Routes))
	for _, route := range info.Routes {
		routes = append(routes, map[string]any{
			"providerId": route.ProviderID,
			"model":      route.Model,
		})
	}
	return map[string]any{
		"feature":       info.Feature,
		"enabled":       info.Enabled,
		"limitPerHour":  info.LimitPerHour,
		"maxInputChars": info.MaxInputChars,
		"routes":        routes,
	}
}

func adminAIError(err error) error {
	switch {
	case errors.Is(err, ai.ErrNoSuchProvider):
		return apierr.NewInvalidParamWithReason("AI provider does not exist")
	case errors.Is(err, ai.ErrInvalidProvider):
		return apierr.NewInvalidParamWithReason("AI provider configuration is invalid")
	case errors.Is(err, ai.ErrInvalidFeature):
		return apierr.NewInvalidParamWithReason("AI feature is not supported")
	case errors.Is(err, ai.ErrInvalidSetting):
		return apierr.NewInvalidParamWithReason("AI feature setting is invalid")
	case errors.Is(err, ai.ErrInvalidRoute):
		return apierr.NewInvalidParamWithReason("AI route is invalid")
	default:
		return err
	}
}

func aiRoutesParam(params api.Params) ([]ai.Route, error) {
	raw, present := params["routes"]
	if !present {
		return nil, apierr.NewInvalidParam()
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	routes := make([]ai.Route, 0, len(items))
	for _, item := range items {
		object, ok := item.(map[string]any)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		providerID, ok := object["providerId"].(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		model, ok := object["model"].(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		routes = append(routes, ai.Route{ProviderID: providerID, Model: model})
	}
	return routes, nil
}

func adminAIProviders(ctx context.Context, req *api.Request) (any, error) {
	providers, err := req.Deps.AI.Providers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(providers))
	for _, provider := range providers {
		out = append(out, packAIProvider(provider))
	}
	return out, nil
}

func adminAIProviderCreate(ctx context.Context, req *api.Request) (any, error) {
	name, err := requiredStringParam(req.Params, "name")
	if err != nil {
		return nil, err
	}
	baseURL, err := requiredStringParam(req.Params, "baseUrl")
	if err != nil {
		return nil, err
	}
	apiKey, err := optionalStringParam(req.Params, "apiKey")
	if err != nil {
		return nil, err
	}
	key := ""
	if apiKey != nil {
		key = *apiKey
	}
	created, err := req.Deps.AI.CreateProvider(ctx, name, baseURL, key)
	if err != nil {
		return nil, adminAIError(err)
	}
	return packAIProvider(created), nil
}

func adminAIProviderUpdate(ctx context.Context, req *api.Request) (any, error) {
	providerID, err := requiredStringParam(req.Params, "providerId")
	if err != nil {
		return nil, err
	}
	name, err := optionalStringParam(req.Params, "name")
	if err != nil {
		return nil, err
	}
	baseURL, err := optionalStringParam(req.Params, "baseUrl")
	if err != nil {
		return nil, err
	}
	apiKey, err := optionalStringParam(req.Params, "apiKey")
	if err != nil {
		return nil, err
	}
	updated, err := req.Deps.AI.UpdateProvider(ctx, providerID, name, baseURL, apiKey)
	if err != nil {
		return nil, adminAIError(err)
	}
	return packAIProvider(updated), nil
}

func adminAIProviderDelete(ctx context.Context, req *api.Request) (any, error) {
	providerID, err := requiredStringParam(req.Params, "providerId")
	if err != nil {
		return nil, err
	}
	if err := req.Deps.AI.DeleteProvider(ctx, providerID); err != nil {
		return nil, adminAIError(err)
	}
	return map[string]any{"deleted": true}, nil
}

func adminAIProviderTest(ctx context.Context, req *api.Request) (any, error) {
	providerID, err := requiredStringParam(req.Params, "providerId")
	if err != nil {
		return nil, err
	}
	if err := req.Deps.AI.TestProvider(ctx, providerID); err != nil {
		if errors.Is(err, ai.ErrNoSuchProvider) {
			return nil, adminAIError(err)
		}
		message := err.Error()
		if utf8.RuneCountInString(message) > 300 {
			message = string([]rune(message)[:300])
		}
		return map[string]any{"ok": false, "error": message}, nil
	}
	return map[string]any{"ok": true}, nil
}

func adminAIFeatures(ctx context.Context, req *api.Request) (any, error) {
	features, err := req.Deps.AI.FeatureList(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(features))
	for _, feature := range features {
		out = append(out, packAIFeature(feature))
	}
	return out, nil
}

func adminAIFeatureUpdate(ctx context.Context, req *api.Request) (any, error) {
	feature, err := requiredStringParam(req.Params, "feature")
	if err != nil {
		return nil, err
	}
	enabled, err := requiredBoolParam(req.Params, "enabled")
	if err != nil {
		return nil, err
	}
	limitPerHour, err := requiredIntParam(req.Params, "limitPerHour")
	if err != nil {
		return nil, err
	}
	maxInputChars, err := requiredIntParam(req.Params, "maxInputChars")
	if err != nil {
		return nil, err
	}
	routes, err := aiRoutesParam(req.Params)
	if err != nil {
		return nil, err
	}
	updated, err := req.Deps.AI.UpdateFeature(ctx, feature, enabled, limitPerHour, maxInputChars, routes)
	if err != nil {
		return nil, adminAIError(err)
	}
	return packAIFeature(updated), nil
}
