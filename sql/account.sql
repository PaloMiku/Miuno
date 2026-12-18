-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The account a caller holds: the password that is lost, the address
-- of the mail that is verified and the signup that waits for its mail.
--
-- The upstream implementation lives in
-- packages/backend/src/server/api/endpoints/request-reset-password.ts and in
-- the endpoints around it. The endpoint of a lost password answers
-- the same way whether the account, the address or the verification is
-- missing, so that the endpoint does not tell the caller which of the three
-- it was.

-- name: LocalUserIDOfUsernameLower :one
SELECT id FROM "user" WHERE "usernameLower" = sqlc.arg('username_lower') AND host IS NULL;

-- name: UserProfileEmailOfUser :one
SELECT email, "emailVerified" FROM user_profile WHERE "userId" = sqlc.arg('user_id');

-- name: PasswordResetRequestCreate :exec
INSERT INTO password_reset_request (id, token, "userId")
VALUES (sqlc.arg('id'), sqlc.arg('token'), sqlc.arg('user_id'));

-- name: PasswordResetRequestOfToken :one
SELECT id, "userId" FROM password_reset_request WHERE token = sqlc.arg('token');

-- name: UserProfileSetPassword :exec
UPDATE user_profile SET password = sqlc.arg('password') WHERE "userId" = sqlc.arg('user_id');

-- name: PasswordResetRequestDelete :exec
DELETE FROM password_reset_request WHERE id = sqlc.arg('id');

-- name: UserProfileOfVerifyCode :one
SELECT "userId" FROM user_profile WHERE "emailVerifyCode" = sqlc.arg('code');

-- name: UserProfileVerifyEmail :exec
UPDATE user_profile
SET "emailVerified" = true, "emailVerifyCode" = NULL
WHERE "userId" = sqlc.arg('user_id');

-- name: UserProfileEmailChange :exec
--
-- The address of the mail changes and waits for its verification: the client
-- answers with the code that the mail carries.
UPDATE user_profile
SET email = sqlc.arg('email')::text, "emailVerified" = false, "emailVerifyCode" = NULL
WHERE "userId" = sqlc.arg('user_id');

-- name: UserProfileEmailVerifyCodeSet :exec
UPDATE user_profile SET "emailVerifyCode" = sqlc.arg('code')::text
WHERE "userId" = sqlc.arg('user_id');

-- name: UserProfileEmailSetVerified :exec
--
-- The address is given to the account already verified, because the instance
-- answered the signup itself: a signup that waits for an approval has no
-- session in which the client could verify the address afterwards.
UPDATE user_profile
SET email = sqlc.arg('email')::text, "emailVerified" = true, "emailVerifyCode" = NULL
WHERE "userId" = sqlc.arg('user_id');

-- name: UserPendingCreate :exec
INSERT INTO user_pending (id, code, username, email, password)
VALUES (sqlc.arg('id'), sqlc.arg('code'), sqlc.arg('username'), sqlc.arg('email'), sqlc.arg('password'));

-- name: UserPendingOfCode :one
SELECT id, code, username, email, password FROM user_pending WHERE code = sqlc.arg('code');

-- name: UserPendingDelete :exec
DELETE FROM user_pending WHERE id = sqlc.arg('id');
