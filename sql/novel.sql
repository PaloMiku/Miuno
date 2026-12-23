-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

-- name: NovelList :many
SELECT n.id, n.title, n.series, n.author_id, n.draft, u.username,
       left(n.body, 120) AS excerpt, char_length(n.body) AS length
FROM novel n JOIN "user" u ON u.id = n.author_id
WHERE NOT u."isDeleted" AND NOT u."isSuspended"
  AND (NOT n.draft OR n.author_id = sqlc.arg(owner)::varchar)
  AND (sqlc.arg(author)::varchar = '' OR n.author_id = sqlc.arg(author))
  AND (sqlc.arg(series_name)::varchar = '' OR n.series = sqlc.arg(series_name))
  AND (sqlc.arg(before_id)::varchar = '' OR n.id < sqlc.arg(before_id))
ORDER BY n.id DESC LIMIT 20;

-- name: NovelShow :one
SELECT n.*, u.username FROM novel n JOIN "user" u ON u.id = n.author_id
WHERE n.id = $1 AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND (NOT n.draft OR n.author_id = sqlc.arg(viewer)::varchar);

-- name: NovelCreate :exec
INSERT INTO novel (id, author_id, title, series, body, draft) VALUES ($1,$2,$3,$4,$5,$6);

-- name: NovelUpdate :execrows
UPDATE novel SET title = $3, series = $4, body = $5, draft = $6
WHERE id = $1 AND author_id = $2;

-- name: NovelDelete :execrows
DELETE FROM novel WHERE id = $1 AND author_id = $2;
