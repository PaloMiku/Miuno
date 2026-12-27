-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The jobs of the queue of the instance that clean and count.
--
-- The upstream implementation lives in the processors of the queue under
-- packages/backend/src/queue/processors. A job runs from time to time, and the
-- rows it takes away are the ones that are past their use.

-- name: SystemMutingExpiredDelete :execrows
DELETE FROM muting WHERE "expiresAt" IS NOT NULL AND "expiresAt" < now();

-- name: SystemChannelMutingExpiredDelete :execrows
DELETE FROM channel_muting WHERE "expiresAt" IS NOT NULL AND "expiresAt" < now();

-- name: SystemOldAddressesDelete :execrows
DELETE FROM user_ip WHERE "createdAt" < now() - interval '90 days';

-- name: SystemExpiredAssignmentsDelete :execrows
DELETE FROM role_assignment WHERE "expiresAt" IS NOT NULL AND "expiresAt" < now();

-- name: SystemRemoteNotesDelete :execrows
DELETE FROM note WHERE id = ANY(sqlc.arg('ids')::text[]);

-- name: SystemRemoteNotesCleaning :one
SELECT
  "enableRemoteNotesCleaning",
  "remoteNotesCleaningExpiryDaysForEachNotes",
  "remoteNotesCleaningMaxProcessingDurationInMinutes"
FROM meta ORDER BY id DESC LIMIT 1;

-- name: SystemRemoteNotesBefore :many
SELECT id FROM note
WHERE "userHost" IS NOT NULL AND id < sqlc.arg('before')::text
ORDER BY id LIMIT sqlc.arg('limit')::int;

-- name: SystemLocalUsersActiveAfter :many
SELECT id FROM "user" WHERE host IS NULL AND "lastActiveDate" > sqlc.arg('since')::timestamptz;

-- name: SystemLocalUsersRegisteredAfter :many
SELECT id FROM "user" WHERE host IS NULL AND id > sqlc.arg('since')::text;

-- name: SystemRetentionCreate :execrows
INSERT INTO retention_aggregation (
  id, "createdAt", "updatedAt", "dateKey", "userIds", "usersCount"
) VALUES (sqlc.arg('id'), now(), now(), sqlc.arg('date_key'), sqlc.arg('user_ids'), sqlc.arg('users_count'))
ON CONFLICT DO NOTHING;

-- name: SystemRetentionOfMonth :many
SELECT id, data, "userIds" FROM retention_aggregation
WHERE "createdAt" > now() - interval '31 days';

-- name: SystemRetentionWrite :exec
UPDATE retention_aggregation SET data = sqlc.arg('data')::jsonb, "updatedAt" = now() WHERE id = sqlc.arg('id');

-- name: SystemReactionsBuffering :one
SELECT COALESCE((SELECT "enableReactionsBuffering" FROM meta ORDER BY id DESC LIMIT 1), FALSE)::boolean;

-- name: SystemModerators :many
SELECT u.id, u."lastActiveDate", profile.email, COALESCE(profile."emailVerified", FALSE)
FROM "user" u
LEFT JOIN user_profile profile ON profile."userId" = u.id
WHERE u.id IN (
  SELECT assign."userId"
  FROM role_assignment assign
  JOIN role ON role.id = assign."roleId"
  WHERE role.target = 'manual'
    AND (role."isModerator" = TRUE OR role."isAdministrator" = TRUE)
    AND (assign."expiresAt" IS NULL OR assign."expiresAt" > now())
) OR (sqlc.narg('root_user_id')::text IS NOT NULL AND u.id = sqlc.narg('root_user_id')::text)
ORDER BY u.id;
