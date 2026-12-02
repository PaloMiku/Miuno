-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The credentials of the accounts of the second factor.
--
-- The upstream implementation lives in
-- packages/backend/src/server/api/endpoints/i/2fa.ts. The key of a
-- credential is written in the form of COSE, and the counter of it is
-- written back after every use of it.

-- name: UserSecurityKeyOf :one
SELECT id, "userId", "publicKey", counter, transports
FROM user_security_key
WHERE id = sqlc.arg('id');

-- name: UserSecurityKeyOfAccount :one
SELECT id, "userId", "publicKey", counter, transports
FROM user_security_key
WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id');

-- name: UserSecurityKeyWriteKey :exec
UPDATE user_security_key SET "publicKey" = sqlc.arg('public_key') WHERE id = sqlc.arg('id');

-- name: UserSecurityKeyWriteCounter :exec
UPDATE user_security_key
SET "lastUsed" = now(), counter = sqlc.arg('counter'),
    "credentialDeviceType" = sqlc.arg('credential_device_type'),
    "credentialBackedUp" = sqlc.arg('credential_backed_up')
WHERE id = sqlc.arg('id');

-- name: UserSecurityKeyList :many
SELECT id, "userId", "publicKey", counter, transports
FROM user_security_key
WHERE "userId" = sqlc.arg('user_id');

-- name: UserSecurityKeyCreate :exec
INSERT INTO user_security_key
  (id, "userId", "publicKey", name, counter, "credentialDeviceType", "credentialBackedUp", transports)
VALUES (
  sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('public_key'), sqlc.arg('name'),
  sqlc.arg('counter'), sqlc.narg('credential_device_type'),
  sqlc.narg('credential_backed_up'), sqlc.narg('transports')::text[]
);
