-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The mutes the accounts of the instance hold of one another, and the mutes
-- of the renotes.
--
-- The upstream implementation lives in
-- packages/backend/src/core/UserMutingService.ts and in
-- packages/backend/src/core/UserRenoteMutingService.ts. A mute may end at a
-- moment the caller names, and the mutes of the renotes are held apart from
-- the mutes of the notes.

-- name: MutingCreate :exec
INSERT INTO muting (id, "muterId", "muteeId", "expiresAt")
VALUES (sqlc.arg('id'), sqlc.arg('muter_id'), sqlc.arg('mutee_id'), sqlc.arg('expires_at'));

-- name: MutingDelete :exec
DELETE FROM muting WHERE "muterId" = sqlc.arg('muter_id') AND "muteeId" = sqlc.arg('mutee_id');

-- name: MutingExistsBetween :one
SELECT EXISTS (SELECT 1 FROM muting WHERE "muterId" = sqlc.arg('muter_id') AND "muteeId" = sqlc.arg('mutee_id'));

-- name: MutingOf :one
SELECT id, "muteeId", "muterId", "expiresAt" FROM muting
WHERE "muterId" = sqlc.arg('muter_id') AND "muteeId" = sqlc.arg('mutee_id');

-- name: MutingList :many
SELECT id, "muteeId", "muterId", "expiresAt" FROM muting
WHERE "muterId" = sqlc.arg('muter_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: MutingListAsc :many
SELECT id, "muteeId", "muterId", "expiresAt" FROM muting
WHERE "muterId" = sqlc.arg('muter_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: RenoteMutingCreate :exec
INSERT INTO renote_muting (id, "muterId", "muteeId")
VALUES (sqlc.arg('id'), sqlc.arg('muter_id'), sqlc.arg('mutee_id'));

-- name: RenoteMutingDelete :exec
DELETE FROM renote_muting WHERE "muterId" = sqlc.arg('muter_id') AND "muteeId" = sqlc.arg('mutee_id');

-- name: RenoteMutingExists :one
SELECT EXISTS (SELECT 1 FROM renote_muting WHERE "muterId" = sqlc.arg('muter_id') AND "muteeId" = sqlc.arg('mutee_id'));

-- name: RenoteMutingOf :one
SELECT id, "muteeId", "muterId" FROM renote_muting
WHERE "muterId" = sqlc.arg('muter_id') AND "muteeId" = sqlc.arg('mutee_id');

-- name: RenoteMutingList :many
SELECT id, "muteeId", "muterId" FROM renote_muting
WHERE "muterId" = sqlc.arg('muter_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: RenoteMutingListAsc :many
SELECT id, "muteeId", "muterId" FROM renote_muting
WHERE "muterId" = sqlc.arg('muter_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');
