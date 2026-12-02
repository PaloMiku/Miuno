-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The invitation codes of the instance.
--
-- The upstream implementation lives in
-- packages/backend/src/core/SignupApiService.ts and in the endpoints
-- packages/backend/src/server/api/endpoints/invite. A code is reserved once,
-- and the signup that waits for a mail holds it until the mail is answered.

-- name: InviteCreate :exec
INSERT INTO registration_ticket (id, code, "expiresAt", "createdById")
VALUES (sqlc.arg('id'), sqlc.arg('code'), sqlc.arg('expires_at'), sqlc.arg('created_by_id'));

-- name: InviteOfID :one
SELECT * FROM registration_ticket WHERE id = sqlc.arg('id');

-- name: InviteOfCode :one
SELECT * FROM registration_ticket WHERE code = sqlc.arg('code');

-- name: InviteClaim :execrows
UPDATE registration_ticket SET "usedAt" = sqlc.arg('used_at')::timestamptz
WHERE id = sqlc.arg('id') AND "usedById" IS NULL AND "usedAt" IS NULL;

-- name: InviteClaimWithMail :execrows
UPDATE registration_ticket SET "usedAt" = sqlc.arg('used_at')::timestamptz
WHERE id = sqlc.arg('id') AND "usedById" IS NULL
  AND ("usedAt" IS NULL OR ("usedAt" <= sqlc.arg('stale_at')::timestamptz AND "pendingUserId" IS NULL));

-- name: InviteBindPending :exec
UPDATE registration_ticket SET "pendingUserId" = sqlc.arg('pending_user_id') WHERE id = sqlc.arg('id');

-- name: InviteDetachPending :execrows
UPDATE registration_ticket SET "pendingUserId" = NULL
WHERE id = sqlc.arg('id') AND "pendingUserId" = sqlc.arg('pending_user_id') AND "usedById" IS NULL;

-- name: InviteOfPendingUser :one
SELECT * FROM registration_ticket WHERE "pendingUserId" = sqlc.arg('pending_user_id');

-- name: InviteUse :exec
UPDATE registration_ticket SET "usedById" = sqlc.arg('used_by_id'), "pendingUserId" = NULL
WHERE id = sqlc.arg('id');

-- name: InviteRelease :exec
UPDATE registration_ticket SET "usedAt" = NULL, "pendingUserId" = NULL
WHERE id = sqlc.arg('id') AND "usedById" IS NULL;

-- name: InviteDelete :exec
DELETE FROM registration_ticket WHERE id = sqlc.arg('id');

-- name: InviteList :many
SELECT * FROM registration_ticket
WHERE "createdById" = sqlc.arg('created_by_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: InviteListAsc :many
SELECT * FROM registration_ticket
WHERE "createdById" = sqlc.arg('created_by_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: InviteCountInCycle :one
SELECT count(*) FROM registration_ticket
WHERE id > sqlc.arg('since') AND "createdById" = sqlc.arg('created_by_id');

-- name: InviteAdminList :many
SELECT * FROM registration_ticket
WHERE "usedById" IS NULL
ORDER BY id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: InviteAdminListUsed :many
SELECT * FROM registration_ticket
WHERE "usedById" IS NOT NULL
ORDER BY id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: InviteAdminListExpired :many
SELECT * FROM registration_ticket
WHERE "expiresAt" < now()
ORDER BY id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: InviteAdminListAll :many
SELECT * FROM registration_ticket
ORDER BY id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: InviteAdminListUsedByUse :many
SELECT * FROM registration_ticket
WHERE "usedById" IS NOT NULL
ORDER BY "usedAt" DESC NULLS LAST
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: InviteAdminListUsedByUseAsc :many
SELECT * FROM registration_ticket
WHERE "usedById" IS NOT NULL
ORDER BY "usedAt" ASC NULLS FIRST
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: InviteAdminListExpiredByUse :many
SELECT * FROM registration_ticket
WHERE "expiresAt" < now()
ORDER BY "usedAt" DESC NULLS LAST
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: InviteAdminListExpiredByUseAsc :many
SELECT * FROM registration_ticket
WHERE "expiresAt" < now()
ORDER BY "usedAt" ASC NULLS FIRST
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: InviteAdminListAllByUse :many
SELECT * FROM registration_ticket
ORDER BY "usedAt" DESC NULLS LAST
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: InviteAdminListAllByUseAsc :many
SELECT * FROM registration_ticket
ORDER BY "usedAt" ASC NULLS FIRST
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');
