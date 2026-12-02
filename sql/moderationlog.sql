-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The log of the actions of the moderators.
--
-- The upstream implementation lives in
-- packages/backend/src/core/ModerationLogService.ts. It keeps a document of
-- the details of every action beside the row of the action itself.
--
-- The list of the actions is paginated, and the direction of the pagination
-- depends on which end of the list the caller asked for: a list that names
-- the newest row of it walks down the list, and a list that names the oldest
-- one walks up. The two directions are two queries rather than one query
-- whose order is built at runtime, because the queries of the port are
-- static.

-- name: ModerationLogCreate :exec
INSERT INTO moderation_log (id, "userId", type, info)
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('type'), sqlc.arg('info')::jsonb);

-- name: ModerationLogList :many
SELECT id, "userId", type, info
FROM moderation_log
WHERE (sqlc.narg('type')::text IS NULL OR type = sqlc.narg('type')::text)
  AND (sqlc.narg('user_id')::text IS NULL OR "userId" = sqlc.narg('user_id')::text)
  AND (sqlc.narg('search')::text IS NULL OR info::text ILIKE sqlc.narg('search')::text)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: ModerationLogListAsc :many
SELECT id, "userId", type, info
FROM moderation_log
WHERE (sqlc.narg('type')::text IS NULL OR type = sqlc.narg('type')::text)
  AND (sqlc.narg('user_id')::text IS NULL OR "userId" = sqlc.narg('user_id')::text)
  AND (sqlc.narg('search')::text IS NULL OR info::text ILIKE sqlc.narg('search')::text)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');
