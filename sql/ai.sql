-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

-- name: AIProviderList :many
SELECT * FROM ai_provider ORDER BY "createdAt", id;

-- name: AIProviderGet :one
SELECT * FROM ai_provider WHERE id = $1;

-- name: AIProviderCreate :one
INSERT INTO ai_provider (id, name, "baseUrl", "apiKey", "createdAt", "updatedAt")
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(base_url), sqlc.arg(api_key), sqlc.arg(created_at), sqlc.arg(updated_at))
RETURNING *;

-- name: AIProviderUpdate :one
UPDATE ai_provider
SET name = sqlc.arg(name),
    "baseUrl" = sqlc.arg(base_url),
    "apiKey" = sqlc.arg(api_key),
    "updatedAt" = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: AIProviderDelete :execrows
DELETE FROM ai_provider WHERE id = sqlc.arg(id);

-- name: AIFeatureRouteList :many
SELECT * FROM ai_feature_route ORDER BY feature, "position";

-- name: AIFeatureRouteListByFeature :many
SELECT * FROM ai_feature_route WHERE feature = sqlc.arg(feature) ORDER BY "position";

-- name: AIFeatureRouteProviders :many
SELECT r.feature, r."position", r.model, p.id AS provider_id, p.name, p."baseUrl", p."apiKey"
FROM ai_feature_route AS r
JOIN ai_provider AS p ON p.id = r."providerId"
WHERE r.feature = sqlc.arg(feature)
ORDER BY r."position";

-- name: AIFeatureRouteDelete :exec
DELETE FROM ai_feature_route WHERE feature = sqlc.arg(feature);

-- name: AIFeatureRouteInsert :exec
INSERT INTO ai_feature_route (feature, "position", "providerId", model)
VALUES (sqlc.arg(feature), sqlc.arg(position), sqlc.arg(provider_id), sqlc.arg(model));

-- name: AIFeatureSettingList :many
SELECT * FROM ai_feature_setting ORDER BY feature;

-- name: AIFeatureSettingGet :one
SELECT * FROM ai_feature_setting WHERE feature = sqlc.arg(feature);

-- name: AIFeatureSettingUpsert :one
INSERT INTO ai_feature_setting (feature, enabled, "limitPerHour", "maxInputChars", "updatedAt")
VALUES (sqlc.arg(feature), sqlc.arg(enabled), sqlc.arg(limit_per_hour), sqlc.arg(max_input_chars), sqlc.arg(updated_at))
ON CONFLICT (feature) DO UPDATE SET
    enabled = EXCLUDED.enabled,
    "limitPerHour" = EXCLUDED."limitPerHour",
    "maxInputChars" = EXCLUDED."maxInputChars",
    "updatedAt" = EXCLUDED."updatedAt"
RETURNING *;
