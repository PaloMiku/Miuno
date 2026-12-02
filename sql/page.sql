-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The pages of the instance, the marks they take and the count of the pages a
-- note is embedded in.
--
-- The upstream implementation lives in
-- packages/backend/src/core/PageEntityService.ts and in the endpoints
-- packages/backend/src/server/api/endpoints/pages and page. A mark is written
-- once, and the count of the marks of the page is written with it.

-- name: PageCreate :exec
INSERT INTO page (id, "updatedAt", title, name, summary, "alignCenter", font,
  "userId", "eyeCatchingImageId", content, variables, visibility,
  "visibleUserIds", "likedCount", "hideTitleWhenPinned", script)
VALUES (sqlc.arg('id'), sqlc.arg('moment'), sqlc.arg('title'), sqlc.arg('name'),
  sqlc.narg('summary'), sqlc.arg('align_center'), sqlc.arg('font'),
  sqlc.arg('user_id'), sqlc.narg('eye_catching_image_id'), sqlc.arg('content'),
  sqlc.arg('variables'), 'public', '{}', 0, sqlc.arg('hide_title_when_pinned'),
  sqlc.arg('script'));

-- name: PageUpdate :exec
UPDATE page SET
  "updatedAt" = sqlc.arg('moment'),
  title = COALESCE(sqlc.narg('title')::text, title),
  name = COALESCE(sqlc.narg('name')::text, name),
  summary = CASE WHEN sqlc.arg('summary_given')::boolean
    THEN sqlc.narg('summary')::text ELSE summary END,
  "alignCenter" = COALESCE(sqlc.narg('align_center')::boolean, "alignCenter"),
  font = COALESCE(sqlc.narg('font')::text, font),
  "eyeCatchingImageId" = CASE WHEN sqlc.arg('eye_catching_image_given')::boolean
    THEN sqlc.narg('eye_catching_image_id')::text ELSE "eyeCatchingImageId" END,
  content = CASE WHEN sqlc.narg('content')::jsonb IS NULL
    THEN content ELSE sqlc.narg('content')::jsonb END,
  variables = CASE WHEN sqlc.narg('variables')::jsonb IS NULL
    THEN variables ELSE sqlc.narg('variables')::jsonb END,
  "hideTitleWhenPinned" = COALESCE(sqlc.narg('hide_title_when_pinned')::boolean, "hideTitleWhenPinned"),
  script = COALESCE(sqlc.narg('script')::text, script)
WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id');

-- name: PageDelete :exec
DELETE FROM page WHERE id = sqlc.arg('id');

-- name: PageOfID :one
SELECT * FROM page WHERE id = sqlc.arg('id');

-- name: PageOfIDForUpdate :one
SELECT * FROM page WHERE id = sqlc.arg('id') FOR UPDATE;

-- name: PageOfOwnerName :one
SELECT * FROM page WHERE "userId" = sqlc.arg('user_id') AND name = sqlc.arg('name');

-- name: PageOfOwnerNameExcept :one
SELECT * FROM page
WHERE "userId" = sqlc.arg('user_id') AND name = sqlc.arg('name') AND id != sqlc.arg('id');

-- name: PageFeatured :many
SELECT * FROM page
WHERE visibility = 'public' AND "likedCount" > 0
ORDER BY "likedCount" DESC, id DESC
LIMIT 10;

-- name: PagesOfOwner :many
SELECT * FROM page
WHERE "userId" = sqlc.arg('user_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: PublicPagesOfOwner :many
SELECT * FROM page
WHERE "userId" = sqlc.arg('user_id') AND visibility = 'public'
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: PageLikeOf :one
SELECT * FROM page_like
WHERE "pageId" = sqlc.arg('page_id') AND "userId" = sqlc.arg('user_id');

-- name: PageLikeCreate :exec
INSERT INTO page_like (id, "userId", "pageId")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('page_id'));

-- name: PageLikeDelete :exec
DELETE FROM page_like WHERE id = sqlc.arg('id');

-- name: PageLikedCountIncrement :exec
UPDATE page SET "likedCount" = "likedCount" + 1 WHERE id = sqlc.arg('id');

-- name: PageLikedCountDecrement :exec
UPDATE page SET "likedCount" = "likedCount" - 1 WHERE id = sqlc.arg('id');

-- name: PageLikeIDsOfUser :many
SELECT "pageId" FROM page_like
WHERE "userId" = sqlc.arg('user_id')
  AND "pageId" = ANY(sqlc.arg('page_ids')::text[]);

-- name: PageLikesOfUser :many
SELECT sqlc.embed(page), page_like.id AS like_id
FROM page_like
JOIN page ON page.id = page_like."pageId"
WHERE page_like."userId" = sqlc.arg('user_id')
  AND (sqlc.narg('since_id')::text IS NULL OR page_like.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR page_like.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN page_like.id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN page_like.id END DESC
LIMIT sqlc.arg('limit');

-- name: NotePageCountIncrement :exec
UPDATE note SET "pageCount" = "pageCount" + 1 WHERE id = sqlc.arg('id');

-- name: NotePageCountDecrement :exec
UPDATE note SET "pageCount" = GREATEST("pageCount" - 1, 0) WHERE id = sqlc.arg('id');
