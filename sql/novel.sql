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
INSERT INTO novel (id, author_id, book_id, title, series, body, draft)
VALUES ($1,$2,$3,$4,$5,$6,$7);

-- name: NovelUpdate :execrows
UPDATE novel SET title = $3, series = $4, body = $5, draft = $6
WHERE id = $1 AND author_id = $2;

-- name: NovelDelete :execrows
DELETE FROM novel WHERE id = $1 AND author_id = $2;

-- name: NovelBookIDForSeries :one
SELECT n.book_id
FROM novel n
JOIN novel_book b ON b.id = n.book_id
WHERE n.author_id = sqlc.arg(author_id)::varchar
  AND n.series = sqlc.arg(series)::varchar
ORDER BY n.id ASC
LIMIT 1;

-- name: NovelBookCreate :exec
INSERT INTO novel_book (id, author_id, title, description, cover_file_id)
VALUES (
    sqlc.arg(id)::varchar,
    sqlc.arg(author_id)::varchar,
    sqlc.arg(title)::varchar,
    sqlc.arg(description)::varchar,
    sqlc.narg(cover_file_id)::varchar
);

-- name: NovelBookUpdate :execrows
UPDATE novel_book
SET title = sqlc.arg(title)::varchar,
    description = sqlc.arg(description)::varchar,
    cover_file_id = CASE
        WHEN sqlc.arg(cover_file_given)::boolean THEN sqlc.narg(cover_file_id)::varchar
        ELSE cover_file_id
    END
WHERE id = sqlc.arg(id)::varchar
  AND author_id = sqlc.arg(author_id)::varchar;

-- name: NovelBookListPublic :many
SELECT b.id, b.author_id, u.username, b.title, b.description, b.cover_file_id,
       stat.chapter_count,
       COALESCE(latest.id, '')::varchar AS latest_chapter_id,
       COALESCE(latest.title, '')::varchar AS latest_chapter_title,
       COALESCE(latest.excerpt, '')::varchar AS latest_chapter_excerpt
FROM novel_book b
JOIN "user" u ON u.id = b.author_id
JOIN LATERAL (
    SELECT count(*)::int AS chapter_count
    FROM novel n
    WHERE n.book_id = b.id
      AND NOT n.draft
) stat ON TRUE
LEFT JOIN LATERAL (
    SELECT n.id, n.title, left(n.body, 120) AS excerpt
    FROM novel n
    WHERE n.book_id = b.id
      AND NOT n.draft
    ORDER BY n.id DESC
    LIMIT 1
) latest ON TRUE
WHERE NOT u."isDeleted" AND NOT u."isSuspended"
  AND stat.chapter_count > 0
  AND (sqlc.arg(author_id)::varchar = '' OR b.author_id = sqlc.arg(author_id))
  AND (sqlc.arg(before_id)::varchar = '' OR b.id < sqlc.arg(before_id))
ORDER BY b.id DESC
LIMIT 20;

-- name: NovelBookListMine :many
SELECT b.id, b.author_id, u.username, b.title, b.description, b.cover_file_id,
       stat.chapter_count,
       stat.has_drafts,
       COALESCE(latest.id, '')::varchar AS latest_chapter_id,
       COALESCE(latest.title, '')::varchar AS latest_chapter_title,
       COALESCE(latest.excerpt, '')::varchar AS latest_chapter_excerpt
FROM novel_book b
JOIN "user" u ON u.id = b.author_id
JOIN LATERAL (
    SELECT count(*)::int AS chapter_count,
           COALESCE(bool_or(n.draft), false)::boolean AS has_drafts
    FROM novel n
    WHERE n.book_id = b.id
) stat ON TRUE
LEFT JOIN LATERAL (
    SELECT n.id, n.title, left(n.body, 120) AS excerpt
    FROM novel n
    WHERE n.book_id = b.id
    ORDER BY n.id DESC
    LIMIT 1
) latest ON TRUE
WHERE b.author_id = sqlc.arg(owner)::varchar
  AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND (sqlc.arg(before_id)::varchar = '' OR b.id < sqlc.arg(before_id))
ORDER BY b.id DESC
LIMIT 20;

-- name: NovelBookShow :one
SELECT b.id, b.author_id, u.username, b.title, b.description, b.cover_file_id,
       stat.chapter_count,
       stat.has_drafts,
       COALESCE(latest.id, '')::varchar AS latest_chapter_id,
       COALESCE(latest.title, '')::varchar AS latest_chapter_title,
       COALESCE(latest.excerpt, '')::varchar AS latest_chapter_excerpt,
       EXISTS (
           SELECT 1
           FROM novel_bookshelf s
           WHERE s.user_id = sqlc.arg(viewer)::varchar
             AND s.book_id = b.id
       ) AS in_bookshelf
FROM novel_book b
JOIN "user" u ON u.id = b.author_id
JOIN LATERAL (
    SELECT count(*)::int AS chapter_count,
           COALESCE(bool_or(n.draft), false)::boolean AS has_drafts
    FROM novel n
    WHERE n.book_id = b.id
      AND (NOT n.draft OR b.author_id = sqlc.arg(viewer)::varchar)
) stat ON TRUE
LEFT JOIN LATERAL (
    SELECT n.id, n.title, left(n.body, 120) AS excerpt
    FROM novel n
    WHERE n.book_id = b.id
      AND (NOT n.draft OR b.author_id = sqlc.arg(viewer)::varchar)
    ORDER BY n.id DESC
    LIMIT 1
) latest ON TRUE
WHERE b.id = sqlc.arg(book_id)::varchar
  AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND (b.author_id = sqlc.arg(viewer)::varchar OR stat.chapter_count > 0);

-- name: NovelBookVisible :one
SELECT EXISTS (
    SELECT 1
    FROM novel_book b
    JOIN "user" u ON u.id = b.author_id
    WHERE b.id = sqlc.arg(book_id)::varchar
      AND NOT u."isDeleted" AND NOT u."isSuspended"
      AND (
          b.author_id = sqlc.arg(viewer)::varchar
          OR EXISTS (
              SELECT 1 FROM novel n
              WHERE n.book_id = b.id AND NOT n.draft
          )
      )
);

-- name: NovelBookChapters :many
SELECT n.id, n.title, n.series, n.author_id, n.draft, u.username,
       left(n.body, 120) AS excerpt, char_length(n.body) AS length
FROM novel n
JOIN novel_book b ON b.id = n.book_id
JOIN "user" u ON u.id = n.author_id
WHERE n.book_id = sqlc.arg(book_id)::varchar
  AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND (
      b.author_id = sqlc.arg(viewer)::varchar
      OR EXISTS (
          SELECT 1 FROM novel pub
          WHERE pub.book_id = b.id AND NOT pub.draft
      )
  )
  AND (NOT n.draft OR b.author_id = sqlc.arg(viewer)::varchar)
  AND (sqlc.arg(before_id)::varchar = '' OR n.id < sqlc.arg(before_id))
ORDER BY n.id DESC
LIMIT 20;

-- name: NovelBookChapterCreate :execrows
INSERT INTO novel (id, author_id, book_id, title, series, body, draft)
SELECT sqlc.arg(id)::varchar,
       sqlc.arg(author_id)::varchar,
       b.id,
       sqlc.arg(title)::varchar,
       left(b.title, 100)::varchar,
       sqlc.arg(body)::text,
       sqlc.arg(draft)::boolean
FROM novel_book b
WHERE b.id = sqlc.arg(book_id)::varchar
  AND b.author_id = sqlc.arg(author_id)::varchar;

-- name: NovelChapterContext :one
SELECT n.id, n.author_id, n.book_id, n.title, n.series, n.body, n.draft,
       b.title AS book_title, b.description AS book_description,
       u.username
FROM novel n
JOIN novel_book b ON b.id = n.book_id
JOIN "user" u ON u.id = n.author_id
WHERE n.id = sqlc.arg(chapter_id)::varchar
  AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND (NOT n.draft OR b.author_id = sqlc.arg(viewer)::varchar);

-- name: NovelChapterPrevious :one
SELECT id, title, draft
FROM novel
WHERE book_id = sqlc.arg(book_id)::varchar
  AND (NOT draft OR author_id = sqlc.arg(viewer)::varchar)
  AND id < sqlc.arg(chapter_id)::varchar
ORDER BY id DESC
LIMIT 1;

-- name: NovelChapterNext :one
SELECT id, title, draft
FROM novel
WHERE book_id = sqlc.arg(book_id)::varchar
  AND (NOT draft OR author_id = sqlc.arg(viewer)::varchar)
  AND id > sqlc.arg(chapter_id)::varchar
ORDER BY id ASC
LIMIT 1;

-- name: NovelBookshelfList :many
SELECT s.id AS shelf_id,
       b.id AS book_id,
       b.author_id,
       u.username,
       b.title,
       b.description,
       b.cover_file_id,
       stat.chapter_count,
       stat.has_drafts,
       COALESCE(latest.id, '')::varchar AS latest_chapter_id,
       COALESCE(latest.title, '')::varchar AS latest_chapter_title,
       COALESCE(latest.excerpt, '')::varchar AS latest_chapter_excerpt,
       COALESCE(progress.chapter_id, '')::varchar AS progress_chapter_id,
       COALESCE(progress.chapter_title, '')::varchar AS progress_chapter_title,
       COALESCE(progress.position, 0)::int AS progress_position
FROM novel_bookshelf s
JOIN novel_book b ON b.id = s.book_id
JOIN "user" u ON u.id = b.author_id
JOIN LATERAL (
    SELECT count(*)::int AS chapter_count,
           COALESCE(bool_or(n.draft), false)::boolean AS has_drafts
    FROM novel n
    WHERE n.book_id = b.id
      AND (NOT n.draft OR b.author_id = s.user_id)
) stat ON TRUE
LEFT JOIN LATERAL (
    SELECT n.id, n.title, left(n.body, 120) AS excerpt
    FROM novel n
    WHERE n.book_id = b.id
      AND (NOT n.draft OR b.author_id = s.user_id)
    ORDER BY n.id DESC
    LIMIT 1
) latest ON TRUE
LEFT JOIN LATERAL (
    SELECT p.chapter_id, p.position, n.title AS chapter_title
    FROM novel_reading_progress p
    JOIN novel n ON n.id = p.chapter_id
    WHERE p.user_id = s.user_id
      AND p.book_id = b.id
      AND (NOT n.draft OR b.author_id = s.user_id)
    ORDER BY p.updated_at DESC, p.chapter_id DESC
    LIMIT 1
) progress ON TRUE
WHERE s.user_id = sqlc.arg(owner)::varchar
  AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND (b.author_id = s.user_id OR stat.chapter_count > 0)
  AND (sqlc.arg(before_id)::varchar = '' OR s.id < sqlc.arg(before_id))
ORDER BY s.id DESC
LIMIT 20;

-- name: NovelBookshelfAdd :exec
INSERT INTO novel_bookshelf (id, user_id, book_id)
VALUES (
    sqlc.arg(id)::varchar,
    sqlc.arg(user_id)::varchar,
    sqlc.arg(book_id)::varchar
)
ON CONFLICT (user_id, book_id) DO NOTHING;

-- name: NovelBookshelfRemove :exec
DELETE FROM novel_bookshelf
WHERE user_id = sqlc.arg(user_id)::varchar
  AND book_id = sqlc.arg(book_id)::varchar;

-- name: NovelReadingProgressGet :one
SELECT position
FROM novel_reading_progress
WHERE user_id = sqlc.arg(user_id)::varchar
  AND chapter_id = sqlc.arg(chapter_id)::varchar;

-- name: NovelReadingProgressSave :exec
INSERT INTO novel_reading_progress (user_id, chapter_id, book_id, position, updated_at)
VALUES (
    sqlc.arg(user_id)::varchar,
    sqlc.arg(chapter_id)::varchar,
    sqlc.arg(book_id)::varchar,
    sqlc.arg(position)::int,
    now()
)
ON CONFLICT (user_id, chapter_id) DO UPDATE
SET book_id = EXCLUDED.book_id,
    position = EXCLUDED.position,
    updated_at = now();
