-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The notes the instance shows on the pages of its featured notes.
--
-- The upstream implementation lives in
-- packages/backend/src/server/api/endpoints/featured.ts and in
-- packages/backend/src/server/api/EndpointBase.ts.

-- name: FeaturedAuthorsVisible :one
SELECT NOT EXISTS (
    SELECT 1 FROM "user" u WHERE u.id = sqlc.arg('user_id')::text AND u."isSuspended" = TRUE
  ) AND NOT EXISTS (
    SELECT 1 FROM "user" u WHERE u.id = sqlc.narg('reply_user_id')::text AND u."isSuspended" = TRUE
  ) AND NOT EXISTS (
    SELECT 1 FROM "user" u WHERE u.id = sqlc.narg('renote_user_id')::text AND u."isSuspended" = TRUE
  );
