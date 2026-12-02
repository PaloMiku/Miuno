-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The signups that wait for the approval of a moderator.
--
-- The upstream implementation lives in
-- packages/backend/src/core/SignupService.ts. The signup that waits for its
-- mail is kept in another table, because the code of the mail is the answer
-- of the person who asked.
--
-- The name of a signup that waits belongs to it until a moderator answers,
-- and the name of the instance is unique whatever the case of it, so the
-- search of a name lowercases the name of both sides.

-- name: UserPendingApprovalCreate :exec
INSERT INTO user_pending_approval (id, username, email, password, reason)
VALUES (sqlc.arg('id'), sqlc.arg('username'), sqlc.arg('email'),
        sqlc.arg('password'), sqlc.arg('reason'));

-- name: UserPendingApprovalTaken :one
SELECT EXISTS (
  SELECT 1 FROM user_pending_approval WHERE lower(username) = lower(sqlc.arg('username'))
);

-- name: UserPendingApprovalList :many
SELECT id, username, email, password, reason
FROM user_pending_approval
ORDER BY id;

-- name: UserPendingApprovalFind :one
SELECT id, username, email, password, reason
FROM user_pending_approval
WHERE id = sqlc.arg('id');

-- name: UserPendingApprovalDelete :execrows
DELETE FROM user_pending_approval WHERE id = sqlc.arg('id');
