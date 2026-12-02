-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The notes that the search of the instance reads to fill its index.
--
-- The upstream implementation lives in
-- packages/backend/src/core/SearchService.ts.

-- name: SearchNotesToIndex :many
SELECT * FROM note
WHERE (text IS NOT NULL OR cw IS NOT NULL)
  AND visibility IN ('public', 'home')
  AND (sqlc.arg('last_id')::text = '' OR id > sqlc.arg('last_id')::text)
  AND (NOT sqlc.arg('local_only')::boolean OR "userHost" IS NULL)
ORDER BY id ASC
LIMIT sqlc.arg('limit');
