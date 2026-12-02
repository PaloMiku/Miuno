-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The posts of the gallery of the instance and the likes they take.
--
-- The upstream implementation lives in
-- packages/backend/src/core/GalleryPostEntityService.ts and in the endpoints
-- packages/backend/src/server/api/endpoints/gallery. A like is written once,
-- and the count of the likes of the post is written with it.

-- name: GalleryPostCreate :exec
INSERT INTO gallery_post (id, "updatedAt", title, description, "userId", "fileIds",
  "isSensitive", "likedCount", tags)
VALUES (sqlc.arg('id'), sqlc.arg('moment'), sqlc.arg('title'),
  sqlc.narg('description'), sqlc.arg('user_id'), sqlc.arg('file_ids'),
  sqlc.arg('is_sensitive'), 0, '{}');

-- name: GalleryPostUpdate :exec
UPDATE gallery_post SET
  "updatedAt" = sqlc.arg('moment'),
  title = COALESCE(sqlc.narg('title')::text, title),
  description = CASE WHEN sqlc.arg('description_given')::boolean
    THEN sqlc.narg('description')::text ELSE description END,
  "fileIds" = COALESCE(sqlc.narg('file_ids')::text[], "fileIds"),
  "isSensitive" = sqlc.arg('is_sensitive')
WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id');

-- name: GalleryPostDelete :exec
DELETE FROM gallery_post WHERE id = sqlc.arg('id');

-- name: GalleryPostOfID :one
SELECT * FROM gallery_post WHERE id = sqlc.arg('id');

-- name: GalleryPosts :many
SELECT * FROM gallery_post
WHERE (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: GalleryPostsOfOwner :many
SELECT * FROM gallery_post
WHERE "userId" = sqlc.arg('user_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: GalleryPostsByIDs :many
SELECT * FROM gallery_post
WHERE id = ANY(sqlc.arg('ids')::text[])
ORDER BY "updatedAt" DESC, id DESC;

-- name: GalleryPostsPopular :many
SELECT * FROM gallery_post
WHERE "likedCount" > 0
ORDER BY "likedCount" DESC, id DESC
LIMIT 10;

-- name: GalleryLikeOf :one
SELECT * FROM gallery_like
WHERE "postId" = sqlc.arg('post_id') AND "userId" = sqlc.arg('user_id');

-- name: GalleryLikeCreate :exec
INSERT INTO gallery_like (id, "userId", "postId")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('post_id'));

-- name: GalleryLikeDelete :exec
DELETE FROM gallery_like WHERE id = sqlc.arg('id');

-- name: GalleryLikedCountIncrement :exec
UPDATE gallery_post SET "likedCount" = "likedCount" + 1 WHERE id = sqlc.arg('id');

-- name: GalleryLikedCountDecrement :exec
UPDATE gallery_post SET "likedCount" = "likedCount" - 1 WHERE id = sqlc.arg('id');

-- name: GalleryLikeIDsOfUser :many
SELECT "postId" FROM gallery_like
WHERE "userId" = sqlc.arg('user_id')
  AND "postId" = ANY(sqlc.arg('post_ids')::text[]);

-- name: GalleryLikesOfUser :many
SELECT sqlc.embed(gallery_post), gallery_like.id AS like_id
FROM gallery_like
JOIN gallery_post ON gallery_post.id = gallery_like."postId"
WHERE gallery_like."userId" = sqlc.arg('user_id')
  AND (sqlc.narg('since_id')::text IS NULL OR gallery_like.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR gallery_like.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN gallery_like.id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN gallery_like.id END DESC
LIMIT sqlc.arg('limit');
