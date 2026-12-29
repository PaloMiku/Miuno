-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

-- name: NovelList :many
SELECT n.id, n.title, n.series, n.author_id, n.draft, u.username,
       left(n.body, 120) AS excerpt, char_length(n.body) AS length
FROM novel n JOIN "user" u ON u.id = n.author_id
JOIN novel_book b ON b.id = n.book_id
WHERE NOT u."isDeleted" AND NOT u."isSuspended"
  AND (NOT b.draft OR n.author_id = sqlc.arg(owner)::varchar)
  AND (NOT n.draft OR n.author_id = sqlc.arg(owner)::varchar)
  AND (sqlc.arg(author)::varchar = '' OR n.author_id = sqlc.arg(author))
  AND (sqlc.arg(series_name)::varchar = '' OR n.series = sqlc.arg(series_name))
  AND (sqlc.arg(before_id)::varchar = '' OR n.id < sqlc.arg(before_id))
ORDER BY n.id DESC LIMIT 20;

-- name: NovelShow :one
SELECT n.*, u.username FROM novel n JOIN "user" u ON u.id = n.author_id
JOIN novel_book b ON b.id = n.book_id
WHERE n.id = $1 AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND (n.author_id = sqlc.arg(viewer)::varchar OR (NOT b.draft AND NOT n.draft));

-- name: NovelCreate :exec
INSERT INTO novel (id, author_id, book_id, title, series, body, afterword, draft, position, updated_at)
SELECT sqlc.arg(id)::varchar,
       sqlc.arg(author_id)::varchar,
       sqlc.arg(book_id)::varchar,
       sqlc.arg(title)::varchar,
       sqlc.arg(series)::varchar,
       sqlc.arg(body)::text,
       sqlc.arg(afterword)::text,
       sqlc.arg(draft)::boolean,
       COALESCE((SELECT max(position) + 1 FROM novel existing WHERE existing.book_id = sqlc.arg(book_id)::varchar), 1),
       now();

-- name: NovelUpdate :execrows
UPDATE novel
SET title = sqlc.arg(title)::varchar,
    series = sqlc.arg(series)::varchar,
    body = sqlc.arg(body)::text,
    draft = sqlc.arg(draft)::boolean,
    afterword = CASE
        WHEN sqlc.arg(afterword_set)::boolean THEN sqlc.arg(afterword)::text
        ELSE afterword
    END,
    volume_id = CASE
        WHEN sqlc.arg(volume_set)::boolean THEN sqlc.narg(volume_id)::varchar
        ELSE volume_id
    END,
    updated_at = now()
WHERE id = sqlc.arg(id)::varchar
  AND author_id = sqlc.arg(author_id)::varchar;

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
INSERT INTO novel_book (id, author_id, title, description, cover_file_id, draft)
VALUES (
    sqlc.arg(id)::varchar,
    sqlc.arg(author_id)::varchar,
    sqlc.arg(title)::varchar,
    sqlc.arg(description)::varchar,
    sqlc.narg(cover_file_id)::varchar,
    sqlc.arg(draft)::boolean
);

-- name: NovelBookUpdate :execrows
UPDATE novel_book
SET title = sqlc.arg(title)::varchar,
    description = sqlc.arg(description)::varchar,
    cover_file_id = CASE
        WHEN sqlc.arg(cover_file_given)::boolean THEN sqlc.narg(cover_file_id)::varchar
        ELSE cover_file_id
    END,
    draft = CASE
        WHEN sqlc.arg(draft_given)::boolean THEN sqlc.arg(draft)::boolean
        ELSE draft
    END
WHERE id = sqlc.arg(id)::varchar
  AND author_id = sqlc.arg(author_id)::varchar;

-- name: NovelBookDelete :execrows
DELETE FROM novel_book WHERE id = sqlc.arg(book_id)::varchar AND author_id = sqlc.arg(author_id)::varchar;

-- name: NovelBookListPublic :many
SELECT b.id, b.author_id, u.username, b.title, b.description, b.cover_file_id, b.draft,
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
    ORDER BY n.position DESC, n.id DESC
    LIMIT 1
) latest ON TRUE
WHERE NOT u."isDeleted" AND NOT u."isSuspended"
  AND NOT b.draft
  AND stat.chapter_count > 0
  AND (sqlc.arg(author_id)::varchar = '' OR b.author_id = sqlc.arg(author_id))
  AND (sqlc.arg(before_id)::varchar = '' OR b.id < sqlc.arg(before_id))
ORDER BY b.id DESC
LIMIT 20;

-- name: NovelBookListMine :many
SELECT b.id, b.author_id, u.username, b.title, b.description, b.cover_file_id, b.draft,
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
    ORDER BY n.position DESC, n.id DESC
    LIMIT 1
) latest ON TRUE
WHERE b.author_id = sqlc.arg(owner)::varchar
  AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND (sqlc.arg(before_id)::varchar = '' OR b.id < sqlc.arg(before_id))
ORDER BY b.id DESC
LIMIT 20;

-- name: NovelBookShow :one
SELECT b.id, b.author_id, u.username, b.title, b.description, b.cover_file_id, b.draft,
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
    ORDER BY n.position DESC, n.id DESC
    LIMIT 1
) latest ON TRUE
WHERE b.id = sqlc.arg(book_id)::varchar
  AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND (b.author_id = sqlc.arg(viewer)::varchar OR (NOT b.draft AND stat.chapter_count > 0));

-- name: NovelBookVisible :one
SELECT EXISTS (
    SELECT 1
    FROM novel_book b
    JOIN "user" u ON u.id = b.author_id
    WHERE b.id = sqlc.arg(book_id)::varchar
      AND NOT u."isDeleted" AND NOT u."isSuspended"
      AND (
          b.author_id = sqlc.arg(viewer)::varchar
          OR (
              NOT b.draft
              AND EXISTS (
                  SELECT 1 FROM novel n
                  WHERE n.book_id = b.id AND NOT n.draft
              )
          )
      )
);

-- name: NovelBookChapters :many
SELECT n.id, n.title, n.series, n.author_id, n.draft, n.volume_id, u.username,
       left(n.body, 120) AS excerpt, char_length(n.body) AS length,
       n.position, n.updated_at
FROM novel n
JOIN novel_book b ON b.id = n.book_id
JOIN "user" u ON u.id = n.author_id
WHERE n.book_id = sqlc.arg(book_id)::varchar
  AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND (
      b.author_id = sqlc.arg(viewer)::varchar
      OR (
          NOT b.draft
          AND EXISTS (
              SELECT 1 FROM novel pub
              WHERE pub.book_id = b.id AND NOT pub.draft
          )
      )
  )
  AND (NOT n.draft OR b.author_id = sqlc.arg(viewer)::varchar)
  AND (
      sqlc.arg(before_id)::varchar = ''
      OR (n.position, n.id) < (
          SELECT cursor.position, cursor.id
          FROM novel cursor
          WHERE cursor.id = sqlc.arg(before_id)::varchar AND cursor.book_id = n.book_id
      )
  )
ORDER BY n.position DESC, n.id DESC
LIMIT 20;

-- name: NovelBookChapterCreate :execrows
INSERT INTO novel (id, author_id, book_id, volume_id, title, series, body, afterword, draft, position, updated_at)
SELECT sqlc.arg(id)::varchar,
       sqlc.arg(author_id)::varchar,
       b.id,
       sqlc.narg(volume_id)::varchar,
       sqlc.arg(title)::varchar,
       left(b.title, 100)::varchar,
       sqlc.arg(body)::text,
       sqlc.arg(afterword)::text,
       sqlc.arg(draft)::boolean,
       COALESCE((SELECT max(existing.position) + 1 FROM novel existing WHERE existing.book_id = b.id), 1),
       now()
FROM novel_book b
WHERE b.id = sqlc.arg(book_id)::varchar
  AND b.author_id = sqlc.arg(author_id)::varchar;

-- name: NovelChapterContext :one
SELECT n.id, n.author_id, n.book_id, n.volume_id, n.title, n.series, n.body, n.afterword, n.draft,
       b.title AS book_title, b.description AS book_description,
       u.username
FROM novel n
JOIN novel_book b ON b.id = n.book_id
JOIN "user" u ON u.id = n.author_id
WHERE n.id = sqlc.arg(chapter_id)::varchar
  AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND (b.author_id = sqlc.arg(viewer)::varchar OR (NOT b.draft AND NOT n.draft));

-- name: NovelChapterPrevious :one
SELECT n.id, n.title, n.draft
FROM novel n
JOIN novel_book b ON b.id = n.book_id
WHERE n.book_id = sqlc.arg(book_id)::varchar
  AND (b.author_id = sqlc.arg(viewer)::varchar OR (NOT b.draft AND NOT n.draft))
  AND (n.position, n.id) < (
      SELECT cursor.position, cursor.id
      FROM novel cursor
      WHERE cursor.id = sqlc.arg(chapter_id)::varchar AND cursor.book_id = n.book_id
  )
ORDER BY n.position DESC, n.id DESC
LIMIT 1;

-- name: NovelChapterNext :one
SELECT n.id, n.title, n.draft
FROM novel n
JOIN novel_book b ON b.id = n.book_id
WHERE n.book_id = sqlc.arg(book_id)::varchar
  AND (b.author_id = sqlc.arg(viewer)::varchar OR (NOT b.draft AND NOT n.draft))
  AND (n.position, n.id) > (
      SELECT cursor.position, cursor.id
      FROM novel cursor
      WHERE cursor.id = sqlc.arg(chapter_id)::varchar AND cursor.book_id = n.book_id
  )
ORDER BY n.position ASC, n.id ASC
LIMIT 1;

-- name: NovelBookshelfList :many
SELECT s.id AS shelf_id,
       b.id AS book_id,
       b.author_id,
       u.username,
       b.title,
       b.description,
       b.cover_file_id,
       b.draft,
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
    ORDER BY n.position DESC, n.id DESC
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
  AND (b.author_id = s.user_id OR (NOT b.draft AND stat.chapter_count > 0))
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

-- name: NovelAdminBookList :many
SELECT b.id, b.author_id, u.username, u."isSuspended" AS author_suspended,
       u."isDeleted" AS author_deleted, b.title, b.description, b.cover_file_id, b.draft,
       stat.chapter_count, stat.published_count, stat.draft_count, stat.total_length,
       COALESCE(latest.id, '')::varchar AS latest_chapter_id,
       COALESCE(latest.title, '')::varchar AS latest_chapter_title,
       COALESCE(latest.excerpt, '')::varchar AS latest_chapter_excerpt
FROM novel_book b
JOIN "user" u ON u.id = b.author_id
JOIN LATERAL (
    SELECT count(*)::int AS chapter_count,
           count(*) FILTER (WHERE NOT n.draft)::int AS published_count,
           count(*) FILTER (WHERE n.draft)::int AS draft_count,
           COALESCE(sum(char_length(n.body)), 0)::int AS total_length
    FROM novel n
    WHERE n.book_id = b.id
) stat ON TRUE
LEFT JOIN LATERAL (
    SELECT n.id, n.title, left(n.body, 120) AS excerpt
    FROM novel n
    WHERE n.book_id = b.id
    ORDER BY n.position DESC, n.id DESC
    LIMIT 1
) latest ON TRUE
WHERE (
      sqlc.arg(search)::varchar = ''
      OR b.id ILIKE sqlc.arg(search)::varchar
      OR b.title ILIKE sqlc.arg(search)::varchar
      OR b.description ILIKE sqlc.arg(search)::varchar
      OR u.username ILIKE sqlc.arg(search)::varchar
      OR EXISTS (
          SELECT 1 FROM novel n
          WHERE n.book_id = b.id
            AND (n.title ILIKE sqlc.arg(search)::varchar OR n.body ILIKE sqlc.arg(search)::varchar)
      )
  )
  AND (
      sqlc.arg(status)::varchar = ''
      OR (sqlc.arg(status)::varchar = 'published' AND NOT b.draft AND stat.published_count > 0)
      OR (
          sqlc.arg(status)::varchar = 'draft'
          AND stat.chapter_count > 0
          AND (b.draft OR stat.published_count = 0)
      )
      OR (sqlc.arg(status)::varchar = 'empty' AND stat.chapter_count = 0)
  )
  AND (sqlc.arg(author_id)::varchar = '' OR b.author_id = sqlc.arg(author_id))
  AND (sqlc.arg(before_id)::varchar = '' OR b.id < sqlc.arg(before_id))
ORDER BY b.id DESC
LIMIT 20;

-- name: NovelAdminBookShow :one
SELECT b.id, b.author_id, u.username, u."isSuspended" AS author_suspended,
       u."isDeleted" AS author_deleted, b.title, b.description, b.cover_file_id, b.draft,
       stat.chapter_count, stat.published_count, stat.draft_count, stat.total_length,
       COALESCE(latest.id, '')::varchar AS latest_chapter_id,
       COALESCE(latest.title, '')::varchar AS latest_chapter_title,
       COALESCE(latest.excerpt, '')::varchar AS latest_chapter_excerpt
FROM novel_book b
JOIN "user" u ON u.id = b.author_id
JOIN LATERAL (
    SELECT count(*)::int AS chapter_count,
           count(*) FILTER (WHERE NOT n.draft)::int AS published_count,
           count(*) FILTER (WHERE n.draft)::int AS draft_count,
           COALESCE(sum(char_length(n.body)), 0)::int AS total_length
    FROM novel n
    WHERE n.book_id = b.id
) stat ON TRUE
LEFT JOIN LATERAL (
    SELECT n.id, n.title, left(n.body, 120) AS excerpt
    FROM novel n
    WHERE n.book_id = b.id
    ORDER BY n.position DESC, n.id DESC
    LIMIT 1
) latest ON TRUE
WHERE b.id = sqlc.arg(book_id)::varchar;

-- name: NovelAdminBookChapters :many
SELECT n.id, n.title, n.series, n.author_id, n.draft, n.volume_id, u.username,
       left(n.body, 120) AS excerpt, char_length(n.body) AS length,
       n.position, n.updated_at
FROM novel n
JOIN "user" u ON u.id = n.author_id
WHERE n.book_id = sqlc.arg(book_id)::varchar
  AND (
      sqlc.arg(before_id)::varchar = ''
      OR (n.position, n.id) < (
          SELECT cursor.position, cursor.id
          FROM novel cursor
          WHERE cursor.id = sqlc.arg(before_id)::varchar AND cursor.book_id = n.book_id
      )
  )
ORDER BY n.position DESC, n.id DESC
LIMIT 20;

-- name: NovelAdminChapterShow :one
SELECT n.id, n.author_id, n.book_id, n.volume_id, n.title, n.series, n.body, n.draft,
       b.title AS book_title, b.description AS book_description,
       u.username, u."isSuspended" AS author_suspended, u."isDeleted" AS author_deleted
FROM novel n
JOIN novel_book b ON b.id = n.book_id
JOIN "user" u ON u.id = n.author_id
WHERE n.id = sqlc.arg(chapter_id)::varchar;

-- name: NovelAdminBookUpdate :execrows
UPDATE novel_book
SET title = sqlc.arg(title)::varchar,
    description = sqlc.arg(description)::varchar,
    draft = sqlc.arg(draft)::boolean
WHERE id = sqlc.arg(book_id)::varchar;

-- name: NovelAdminBookDelete :execrows
DELETE FROM novel_book WHERE id = sqlc.arg(book_id)::varchar;

-- name: NovelAdminChapterUpdate :execrows
UPDATE novel
SET title = sqlc.arg(title)::varchar,
    series = sqlc.arg(series)::varchar,
    body = sqlc.arg(body)::text,
    draft = sqlc.arg(draft)::boolean,
    volume_id = CASE
        WHEN sqlc.arg(volume_set)::boolean THEN sqlc.narg(volume_id)::varchar
        ELSE volume_id
    END,
    updated_at = now()
WHERE id = sqlc.arg(chapter_id)::varchar;

-- name: NovelAdminChapterDelete :execrows
DELETE FROM novel WHERE id = sqlc.arg(chapter_id)::varchar;

-- name: NovelVolumeList :many
SELECT v.id, v.book_id, v.author_id, v.title, v.position,
       (
           SELECT count(*)::int
           FROM novel n
           WHERE n.volume_id = v.id
             AND (NOT n.draft OR v.author_id = sqlc.arg(viewer)::varchar)
       ) AS chapter_count
FROM novel_volume v
WHERE v.book_id = sqlc.arg(book_id)::varchar
ORDER BY v.position ASC, v.id ASC;

-- name: NovelVolumeGet :one
SELECT id, book_id, author_id, title
FROM novel_volume
WHERE id = sqlc.arg(volume_id)::varchar;

-- name: NovelVolumeCreate :execrows
INSERT INTO novel_volume (id, author_id, book_id, title, position)
SELECT sqlc.arg(id)::varchar,
       sqlc.arg(author_id)::varchar,
       b.id,
       sqlc.arg(title)::varchar,
       COALESCE((SELECT max(existing.position) + 1 FROM novel_volume existing WHERE existing.book_id = b.id), 1)
FROM novel_book b
WHERE b.id = sqlc.arg(book_id)::varchar
  AND b.author_id = sqlc.arg(author_id)::varchar;

-- name: NovelVolumeUpdate :execrows
UPDATE novel_volume
SET title = sqlc.arg(title)::varchar
WHERE id = sqlc.arg(volume_id)::varchar
  AND author_id = sqlc.arg(author_id)::varchar;

-- name: NovelVolumeDelete :execrows
DELETE FROM novel_volume
WHERE id = sqlc.arg(volume_id)::varchar
  AND author_id = sqlc.arg(author_id)::varchar;

-- name: NovelVolumeSetPosition :execrows
UPDATE novel_volume
SET position = sqlc.arg(position)::int
WHERE id = sqlc.arg(volume_id)::varchar
  AND book_id = sqlc.arg(book_id)::varchar
  AND author_id = sqlc.arg(author_id)::varchar;

-- name: NovelBookOwned :one
SELECT EXISTS (
    SELECT 1 FROM novel_book
    WHERE id = sqlc.arg(book_id)::varchar
      AND author_id = sqlc.arg(author_id)::varchar
);

-- name: NovelBookChapterOwnedIDs :many
SELECT id FROM novel
WHERE book_id = sqlc.arg(book_id)::varchar
  AND author_id = sqlc.arg(author_id)::varchar
  AND id = ANY(sqlc.arg(chapter_ids)::varchar[]);

-- name: NovelVolumeOwnedIDs :many
SELECT id FROM novel_volume
WHERE book_id = sqlc.arg(book_id)::varchar
  AND author_id = sqlc.arg(author_id)::varchar
  AND id = ANY(sqlc.arg(volume_ids)::varchar[]);

-- name: NovelBookChaptersByIDs :many
SELECT n.id, n.title, n.series, n.author_id, n.draft, n.volume_id, u.username,
       left(n.body, 120) AS excerpt, char_length(n.body) AS length,
       n.position, n.updated_at
FROM novel n
JOIN "user" u ON u.id = n.author_id
WHERE n.book_id = sqlc.arg(book_id)::varchar
  AND n.author_id = sqlc.arg(author_id)::varchar
  AND n.id = ANY(sqlc.arg(chapter_ids)::varchar[])
ORDER BY n.position DESC, n.id DESC;

-- name: NovelBookChaptersBatchVolume :execrows
UPDATE novel
SET volume_id = sqlc.narg(volume_id)::varchar,
    updated_at = now()
WHERE book_id = sqlc.arg(book_id)::varchar
  AND author_id = sqlc.arg(author_id)::varchar
  AND id = ANY(sqlc.arg(chapter_ids)::varchar[]);

-- name: NovelBookChaptersBatchDraft :execrows
UPDATE novel
SET draft = sqlc.arg(draft)::boolean,
    updated_at = now()
WHERE book_id = sqlc.arg(book_id)::varchar
  AND author_id = sqlc.arg(author_id)::varchar
  AND id = ANY(sqlc.arg(chapter_ids)::varchar[])
  AND (sqlc.arg(draft)::boolean = false OR btrim(body) <> '');

-- name: NovelBookChaptersBatchDelete :execrows
DELETE FROM novel
WHERE book_id = sqlc.arg(book_id)::varchar
  AND author_id = sqlc.arg(author_id)::varchar
  AND id = ANY(sqlc.arg(chapter_ids)::varchar[]);

-- name: NovelBookChaptersBatchRename :execrows
UPDATE novel
SET title = replace(title, sqlc.arg(find_text)::varchar, sqlc.arg(replace_text)::varchar),
    updated_at = now()
WHERE book_id = sqlc.arg(book_id)::varchar
  AND author_id = sqlc.arg(author_id)::varchar
  AND id = ANY(sqlc.arg(chapter_ids)::varchar[])
  AND btrim(replace(title, sqlc.arg(find_text)::varchar, sqlc.arg(replace_text)::varchar)) <> ''
  AND char_length(replace(title, sqlc.arg(find_text)::varchar, sqlc.arg(replace_text)::varchar)) <= 150;

-- name: NovelBookChapterSetPosition :execrows
UPDATE novel
SET position = sqlc.arg(position)::int
WHERE id = sqlc.arg(chapter_id)::varchar
  AND book_id = sqlc.arg(book_id)::varchar
  AND author_id = sqlc.arg(author_id)::varchar;

-- name: NovelBookChapterPlacements :many
SELECT id, volume_id
FROM novel
WHERE book_id = sqlc.arg(book_id)::varchar
  AND author_id = sqlc.arg(author_id)::varchar
ORDER BY position ASC, id ASC;


-- name: NovelCommentBookList :many
SELECT c.id, c.user_id, u.username, c.book_id, c.chapter_id, c.kind,
       c.paragraph_index, c.body, c.created_at,
       parent_user.username AS reply_username,
       parent.id AS reply_id,
       (SELECT count(*)::int FROM novel_comment_like l WHERE l.comment_id = c.id) AS like_count,
       EXISTS (SELECT 1 FROM novel_comment_like l WHERE l.comment_id = c.id AND l.user_id = sqlc.arg(viewer)::varchar) AS liked,
       (c.user_id = sqlc.arg(viewer)::varchar OR b.author_id = sqlc.arg(viewer)::varchar) AS can_delete
FROM novel_comment c
LEFT JOIN novel_comment parent ON parent.id = c.reply_id
LEFT JOIN "user" parent_user ON parent_user.id = parent.user_id AND NOT parent_user."isDeleted" AND NOT parent_user."isSuspended"
JOIN "user" u ON u.id = c.user_id
JOIN novel_book b ON b.id = c.book_id
JOIN "user" author ON author.id = b.author_id
WHERE c.book_id = sqlc.arg(book_id)::varchar
  AND c.kind = 'book'
  AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND NOT author."isDeleted" AND NOT author."isSuspended"
  AND (
      b.author_id = sqlc.arg(viewer)::varchar
      OR (
          NOT b.draft
          AND EXISTS (SELECT 1 FROM novel n WHERE n.book_id = b.id AND NOT n.draft)
      )
  )
  AND (sqlc.arg(before_id)::varchar = '' OR c.id < sqlc.arg(before_id))
  AND (sqlc.arg(comment_id)::varchar = '' OR c.id = sqlc.arg(comment_id))
ORDER BY c.id DESC
LIMIT 30;

-- name: NovelCommentBookCreate :execrows
INSERT INTO novel_comment (id, user_id, book_id, kind, body)
SELECT sqlc.arg(id)::varchar, sqlc.arg(user_id)::varchar, b.id, 'book', sqlc.arg(body)::text
FROM novel_book b
JOIN "user" author ON author.id = b.author_id
WHERE b.id = sqlc.arg(book_id)::varchar
  AND NOT author."isDeleted" AND NOT author."isSuspended"
  AND (
      b.author_id = sqlc.arg(user_id)::varchar
      OR (
          NOT b.draft
          AND EXISTS (SELECT 1 FROM novel n WHERE n.book_id = b.id AND NOT n.draft)
      )
  );

-- name: NovelCommentChapterBody :one
SELECT n.id, n.book_id, n.body
FROM novel n
JOIN novel_book b ON b.id = n.book_id
JOIN "user" author ON author.id = n.author_id
WHERE n.id = sqlc.arg(chapter_id)::varchar
  AND NOT author."isDeleted" AND NOT author."isSuspended"
  AND (b.author_id = sqlc.arg(viewer)::varchar OR (NOT b.draft AND NOT n.draft));

-- name: NovelCommentChapterList :many
SELECT c.id, c.user_id, u.username, c.book_id, c.chapter_id, c.kind,
       c.paragraph_index, c.body, c.created_at,
       parent_user.username AS reply_username,
       parent.id AS reply_id,
       (SELECT count(*)::int FROM novel_comment_like l WHERE l.comment_id = c.id) AS like_count,
       EXISTS (SELECT 1 FROM novel_comment_like l WHERE l.comment_id = c.id AND l.user_id = sqlc.arg(viewer)::varchar) AS liked,
       (c.user_id = sqlc.arg(viewer)::varchar OR b.author_id = sqlc.arg(viewer)::varchar) AS can_delete
FROM novel_comment c
LEFT JOIN novel_comment parent ON parent.id = c.reply_id
LEFT JOIN "user" parent_user ON parent_user.id = parent.user_id AND NOT parent_user."isDeleted" AND NOT parent_user."isSuspended"
JOIN "user" u ON u.id = c.user_id
JOIN novel n ON n.id = c.chapter_id
JOIN novel_book b ON b.id = n.book_id
JOIN "user" author ON author.id = n.author_id
WHERE c.chapter_id = sqlc.arg(chapter_id)::varchar
  AND c.kind = 'chapter'
  AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND NOT author."isDeleted" AND NOT author."isSuspended"
  AND (b.author_id = sqlc.arg(viewer)::varchar OR (NOT b.draft AND NOT n.draft))
  AND (sqlc.arg(before_id)::varchar = '' OR c.id < sqlc.arg(before_id))
  AND (sqlc.arg(comment_id)::varchar = '' OR c.id = sqlc.arg(comment_id))
ORDER BY c.id DESC
LIMIT 30;

-- name: NovelCommentChapterCreate :execrows
INSERT INTO novel_comment (id, user_id, book_id, chapter_id, kind, body)
SELECT sqlc.arg(id)::varchar, sqlc.arg(user_id)::varchar, n.book_id, n.id,
       'chapter', sqlc.arg(body)::text
FROM novel n
JOIN novel_book b ON b.id = n.book_id
JOIN "user" author ON author.id = n.author_id
WHERE n.id = sqlc.arg(chapter_id)::varchar
  AND NOT author."isDeleted" AND NOT author."isSuspended"
  AND (b.author_id = sqlc.arg(user_id)::varchar OR (NOT b.draft AND NOT n.draft));

-- name: NovelCommentParagraphList :many
SELECT c.id, c.user_id, u.username, c.book_id, c.chapter_id, c.kind,
       c.paragraph_index, c.body, c.created_at,
       parent_user.username AS reply_username,
       parent.id AS reply_id,
       (SELECT count(*)::int FROM novel_comment_like l WHERE l.comment_id = c.id) AS like_count,
       EXISTS (SELECT 1 FROM novel_comment_like l WHERE l.comment_id = c.id AND l.user_id = sqlc.arg(viewer)::varchar) AS liked,
       (c.user_id = sqlc.arg(viewer)::varchar OR b.author_id = sqlc.arg(viewer)::varchar) AS can_delete
FROM novel_comment c
LEFT JOIN novel_comment parent ON parent.id = c.reply_id
LEFT JOIN "user" parent_user ON parent_user.id = parent.user_id AND NOT parent_user."isDeleted" AND NOT parent_user."isSuspended"
JOIN "user" u ON u.id = c.user_id
JOIN novel n ON n.id = c.chapter_id
JOIN novel_book b ON b.id = n.book_id
JOIN "user" author ON author.id = n.author_id
WHERE c.chapter_id = sqlc.arg(chapter_id)::varchar
  AND c.kind = 'paragraph'
  AND c.paragraph_index = sqlc.arg(paragraph_index)::int
  AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND NOT author."isDeleted" AND NOT author."isSuspended"
  AND (b.author_id = sqlc.arg(viewer)::varchar OR (NOT b.draft AND NOT n.draft))
  AND (sqlc.arg(before_id)::varchar = '' OR c.id < sqlc.arg(before_id))
  AND (sqlc.arg(comment_id)::varchar = '' OR c.id = sqlc.arg(comment_id))
ORDER BY c.id DESC
LIMIT 30;

-- name: NovelCommentParagraphCreate :execrows
INSERT INTO novel_comment (id, user_id, book_id, chapter_id, kind, paragraph_index, body)
SELECT sqlc.arg(id)::varchar, sqlc.arg(user_id)::varchar, n.book_id, n.id,
       'paragraph', sqlc.arg(paragraph_index)::int, sqlc.arg(body)::text
FROM novel n
JOIN novel_book b ON b.id = n.book_id
JOIN "user" author ON author.id = n.author_id
WHERE n.id = sqlc.arg(chapter_id)::varchar
  AND NOT author."isDeleted" AND NOT author."isSuspended"
  AND (b.author_id = sqlc.arg(user_id)::varchar OR (NOT b.draft AND NOT n.draft));

-- name: NovelCommentParagraphCounts :many
SELECT COALESCE(c.paragraph_index, 0)::int AS paragraph_index,
       count(*)::int AS comment_count
FROM novel_comment c
JOIN "user" u ON u.id = c.user_id
JOIN novel n ON n.id = c.chapter_id
JOIN novel_book b ON b.id = n.book_id
JOIN "user" author ON author.id = n.author_id
WHERE c.chapter_id = sqlc.arg(chapter_id)::varchar
  AND c.kind = 'paragraph'
  AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND NOT author."isDeleted" AND NOT author."isSuspended"
  AND (b.author_id = sqlc.arg(viewer)::varchar OR (NOT b.draft AND NOT n.draft))
GROUP BY c.paragraph_index
ORDER BY c.paragraph_index;

-- name: NovelCommentDelete :execrows
DELETE FROM novel_comment c
USING novel_book b
WHERE c.id = sqlc.arg(comment_id)::varchar
  AND b.id = c.book_id
  AND (c.user_id = sqlc.arg(user_id)::varchar OR b.author_id = sqlc.arg(user_id)::varchar);

-- name: NovelCommentReply :one
INSERT INTO novel_comment (id, user_id, book_id, chapter_id, kind, paragraph_index, body, reply_id)
SELECT sqlc.arg(id)::varchar, sqlc.arg(user_id)::varchar, c.book_id, c.chapter_id,
       c.kind, c.paragraph_index, sqlc.arg(body)::text, c.id
FROM novel_comment c
JOIN "user" u ON u.id = c.user_id
JOIN novel_book b ON b.id = c.book_id
JOIN "user" author ON author.id = b.author_id
LEFT JOIN novel n ON n.id = c.chapter_id AND n.book_id = b.id
WHERE c.id = sqlc.arg(comment_id)::varchar
  AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND NOT author."isDeleted" AND NOT author."isSuspended"
  AND (b.author_id = sqlc.arg(user_id)::varchar OR (NOT b.draft AND (
      (c.kind = 'book' AND EXISTS (SELECT 1 FROM novel published WHERE published.book_id = b.id AND NOT published.draft))
      OR NOT n.draft
  )))
RETURNING (SELECT parent.user_id FROM novel_comment parent WHERE parent.id = sqlc.arg(comment_id)::varchar)::varchar AS recipient;

-- name: NovelCommentLikeSet :one
WITH target AS (
    SELECT c.user_id AS recipient
    FROM novel_comment c
    JOIN "user" u ON u.id = c.user_id
    JOIN novel_book b ON b.id = c.book_id
    JOIN "user" author ON author.id = b.author_id
    LEFT JOIN novel n ON n.id = c.chapter_id AND n.book_id = b.id
    WHERE c.id = sqlc.arg(comment_id)::varchar
      AND NOT u."isDeleted" AND NOT u."isSuspended"
      AND NOT author."isDeleted" AND NOT author."isSuspended"
      AND (b.author_id = sqlc.arg(user_id)::varchar OR (NOT b.draft AND (
          (c.kind = 'book' AND EXISTS (SELECT 1 FROM novel published WHERE published.book_id = b.id AND NOT published.draft))
          OR NOT n.draft
      )))
), added AS (
    INSERT INTO novel_comment_like (comment_id, user_id)
    SELECT sqlc.arg(comment_id)::varchar, sqlc.arg(user_id)::varchar FROM target WHERE sqlc.arg(liked)::boolean
    ON CONFLICT DO NOTHING
    RETURNING comment_id
), removed AS (
    DELETE FROM novel_comment_like l
    WHERE EXISTS (SELECT 1 FROM target) AND l.comment_id = sqlc.arg(comment_id)::varchar AND l.user_id = sqlc.arg(user_id)::varchar AND NOT sqlc.arg(liked)::boolean
    RETURNING l.comment_id
)
SELECT ((SELECT count(*) FROM novel_comment_like l WHERE l.comment_id = sqlc.arg(comment_id)::varchar)
        + (SELECT count(*) FROM added) - (SELECT count(*) FROM removed))::int AS like_count,
       recipient, EXISTS (SELECT 1 FROM added) AS newly_liked
FROM target;

-- name: NovelAfterwordReactionList :many
SELECT reaction, count(*)::int AS count
FROM novel_afterword_reaction
WHERE novel_id = sqlc.arg(chapter_id)::varchar
GROUP BY reaction
ORDER BY count(*) DESC, reaction ASC;

-- name: NovelAfterwordReactionMine :one
SELECT reaction
FROM novel_afterword_reaction
WHERE novel_id = sqlc.arg(chapter_id)::varchar
  AND user_id = sqlc.arg(user_id)::varchar;

-- name: NovelAfterwordReactionSet :exec
INSERT INTO novel_afterword_reaction (novel_id, user_id, reaction)
VALUES (sqlc.arg(chapter_id)::varchar, sqlc.arg(user_id)::varchar, sqlc.arg(reaction)::varchar)
ON CONFLICT (novel_id, user_id) DO UPDATE SET
    reaction = EXCLUDED.reaction,
    created_at = now();

-- name: NovelAfterwordReactionDelete :exec
DELETE FROM novel_afterword_reaction
WHERE novel_id = sqlc.arg(chapter_id)::varchar
  AND user_id = sqlc.arg(user_id)::varchar;

-- name: NovelNotificationComments :many
SELECT c.id, c.kind, c.paragraph_index, left(c.body, 160)::text AS excerpt, b.title,
       COALESCE(c.chapter_id, (
           SELECT chapter.id FROM novel chapter
           WHERE chapter.book_id = b.id AND (NOT chapter.draft OR b.author_id = sqlc.arg(viewer)::varchar)
           ORDER BY chapter.position ASC, chapter.id ASC LIMIT 1
       ), '')::varchar AS reader_id
FROM novel_comment c
JOIN novel_book b ON b.id = c.book_id
JOIN "user" author ON author.id = b.author_id
JOIN "user" u ON u.id = c.user_id
LEFT JOIN novel n ON n.id = c.chapter_id AND n.book_id = b.id
WHERE c.id = ANY(sqlc.arg(ids)::varchar[])
  AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND NOT author."isDeleted" AND NOT author."isSuspended"
  AND (b.author_id = sqlc.arg(viewer)::varchar OR (NOT b.draft AND (
      (c.kind = 'book' AND EXISTS (SELECT 1 FROM novel published WHERE published.book_id = b.id AND NOT published.draft))
      OR NOT n.draft
  )));
