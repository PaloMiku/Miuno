-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The statuses of the accounts: the emoji and the name an account shows
-- beside its name, and the presence it shows with it.
--
-- The upstream implementation lives in
-- packages/backend/src/models/UserStatus.ts and in the endpoints of the
-- users. The emoji and the name of a status may each be empty on its own,
-- so the two are written as nothing rather than as the empty text.

-- name: UserStatusUpsert :one
INSERT INTO user_status ("userId", emoji, text, "expiresAt", presence, "updatedAt")
VALUES (
  sqlc.arg('user_id'),
  NULLIF(sqlc.arg('emoji')::text, ''),
  NULLIF(sqlc.arg('text')::text, ''),
  sqlc.narg('expires_at'),
  sqlc.arg('presence'),
  now()
)
ON CONFLICT ("userId") DO UPDATE SET
  emoji = EXCLUDED.emoji,
  text = EXCLUDED.text,
  "expiresAt" = EXCLUDED."expiresAt",
  presence = EXCLUDED.presence,
  "updatedAt" = now()
RETURNING "userId", emoji, text, "expiresAt", presence, "updatedAt";

-- name: UserStatusClear :exec
UPDATE user_status
SET emoji = NULL, text = NULL, "expiresAt" = NULL, "updatedAt" = now()
WHERE "userId" = sqlc.arg('user_id');

-- name: UserStatusOf :one
SELECT "userId", emoji, text, "expiresAt", presence, "updatedAt"
FROM user_status
WHERE "userId" = sqlc.arg('user_id');

-- name: UserStatusesOfIDs :many
--
-- The statuses of a page of accounts, read in one query.
SELECT "userId", emoji, text, "expiresAt", presence, "updatedAt"
FROM user_status
WHERE "userId" = ANY(sqlc.arg('ids')::text[]);
