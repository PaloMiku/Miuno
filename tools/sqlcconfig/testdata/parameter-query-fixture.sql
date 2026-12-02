-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
-- name: Fixture :one
SELECT id FROM fixture WHERE "userId" = sqlc.arg('user_id')
  AND domain IS NOT DISTINCT FROM sqlc.narg('domain');
