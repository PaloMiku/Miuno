-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The taking away of the accounts of the instance.
--
-- The upstream implementation lives in
-- packages/backend/src/core/QueueProcessorService.ts and in
-- packages/backend/src/core/UserService.ts. The account is first marked as
-- deleted, and the queue of the database takes it away for good afterwards.

-- name: UserMarkDeleted :exec
UPDATE "user" SET "isDeleted" = true WHERE id = sqlc.arg('id');

-- name: UserDelete :exec
DELETE FROM "user" WHERE id = sqlc.arg('id');

-- name: NoteOfUser :many
SELECT * FROM note WHERE "userId" = sqlc.arg('user_id');
