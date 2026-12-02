-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The advertisements the instance shows.
--
-- The upstream implementation lives in the endpoints
-- packages/backend/src/server/api/endpoints/admin/ad. An advertisement is
-- shown when it has begun, when it has not ended and when the day of the
-- week is one of its days.

-- name: AdCreate :exec
INSERT INTO ad (id, "expiresAt", "startsAt", place, priority, ratio, url, "imageUrl", memo, "dayOfWeek", "isSensitive")
VALUES (sqlc.arg('id'), sqlc.arg('expires_at'), sqlc.arg('starts_at'), sqlc.arg('place'), sqlc.arg('priority'), sqlc.arg('ratio'), sqlc.arg('url'), sqlc.arg('image_url'), sqlc.arg('memo'), sqlc.arg('day_of_week'), sqlc.arg('is_sensitive'));

-- name: AdOfID :one
SELECT * FROM ad WHERE id = sqlc.arg('id');

-- name: AdDelete :exec
DELETE FROM ad WHERE id = sqlc.arg('id');

-- name: AdUpdate :exec
UPDATE ad SET
  url = COALESCE(sqlc.narg('url')::text, url),
  place = COALESCE(sqlc.narg('place')::text, place),
  priority = COALESCE(sqlc.narg('priority')::text, priority),
  ratio = COALESCE(sqlc.narg('ratio')::int, ratio),
  memo = COALESCE(sqlc.narg('memo')::text, memo),
  "imageUrl" = COALESCE(sqlc.narg('image_url')::text, "imageUrl"),
  "expiresAt" = COALESCE(sqlc.narg('expires_at')::timestamptz, "expiresAt"),
  "startsAt" = COALESCE(sqlc.narg('starts_at')::timestamptz, "startsAt"),
  "dayOfWeek" = COALESCE(sqlc.narg('day_of_week')::int, "dayOfWeek"),
  "isSensitive" = COALESCE(sqlc.narg('is_sensitive')::boolean, "isSensitive")
WHERE id = sqlc.arg('id');

-- name: AdRunning :many
SELECT * FROM ad
WHERE "expiresAt" > sqlc.arg('now') AND "startsAt" <= sqlc.arg('now')
  AND ("dayOfWeek" & sqlc.arg('day')::int > 0 OR "dayOfWeek" = 0)
ORDER BY id;

-- The list of the administration.
--
-- The upstream backend appends the condition of the advertisements that are
-- not shown to the conditions of the pagination without grouping it, so the
-- OR of that condition leaves the pagination behind. The port keeps that
-- shape, which is why the query of the advertisements that are not shown
-- names the OR outside the conditions of the pagination.

-- name: AdList :many
SELECT * FROM ad
WHERE (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: AdListAsc :many
SELECT * FROM ad
WHERE (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: AdListPublishing :many
SELECT * FROM ad
WHERE (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
  AND "expiresAt" > sqlc.arg('now')
  AND "startsAt" <= sqlc.arg('now')
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: AdListPublishingAsc :many
SELECT * FROM ad
WHERE (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
  AND "expiresAt" > sqlc.arg('now')
  AND "startsAt" <= sqlc.arg('now')
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: AdListUnpublished :many
SELECT * FROM ad
WHERE (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
   OR ("expiresAt" <= sqlc.arg('now') OR "startsAt" > sqlc.arg('now'))
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: AdListUnpublishedAsc :many
SELECT * FROM ad
WHERE (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
   OR ("expiresAt" <= sqlc.arg('now') OR "startsAt" > sqlc.arg('now'))
ORDER BY id ASC
LIMIT sqlc.arg('limit');
