-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The announcements of the instance and of the accounts of the instance.
--
-- The upstream implementation lives in
-- packages/backend/src/core/AnnouncementService.ts. An announcement that is
-- archived at a moment that has passed is not shown, and an announcement of
-- an account is taken back once the account read it.

-- name: AnnouncementOfID :one
SELECT * FROM announcement WHERE id = sqlc.arg('id');

-- name: AnnouncementCreate :exec
INSERT INTO announcement (id, "updatedAt", text, title, "imageUrl", icon, display,
  "needConfirmationToRead", "isActive", "autoArchiveAt", "forExistingUsers", silence, "userId")
VALUES (sqlc.arg('id'), NULL, sqlc.arg('text'), sqlc.arg('title'), sqlc.arg('image_url'), sqlc.arg('icon'), sqlc.arg('display'),
  sqlc.arg('need_confirmation_to_read'), sqlc.arg('is_active'), sqlc.arg('auto_archive_at'), sqlc.arg('for_existing_users'), sqlc.arg('silence'), sqlc.arg('user_id'));

-- name: AnnouncementUpdate :exec
UPDATE announcement SET
  title = COALESCE(sqlc.narg('title')::text, title),
  text = COALESCE(sqlc.narg('text')::text, text),
  "imageUrl" = CASE WHEN sqlc.arg('clear_image_url')::boolean THEN NULL ELSE COALESCE(sqlc.narg('image_url')::text, "imageUrl") END,
  icon = COALESCE(sqlc.narg('icon')::text, icon),
  display = COALESCE(sqlc.narg('display')::text, display),
  "needConfirmationToRead" = COALESCE(sqlc.narg('need_confirmation_to_read')::boolean, "needConfirmationToRead"),
  "forExistingUsers" = COALESCE(sqlc.narg('for_existing_users')::boolean, "forExistingUsers"),
  silence = COALESCE(sqlc.narg('silence')::boolean, silence),
  "isActive" = COALESCE(sqlc.narg('is_active')::boolean, "isActive"),
  "autoArchiveAt" = CASE WHEN sqlc.arg('clear_auto_archive_at')::boolean THEN NULL ELSE COALESCE(sqlc.narg('auto_archive_at')::timestamptz, "autoArchiveAt") END,
  "updatedAt" = now()
WHERE id = sqlc.arg('id');

-- name: AnnouncementDelete :exec
DELETE FROM announcement WHERE id = sqlc.arg('id');

-- name: AnnouncementReadCount :one
SELECT count(*) FROM announcement_read
WHERE "announcementId" = sqlc.arg('announcement_id') AND "userId" = sqlc.arg('user_id');

-- name: AnnouncementReadCreate :exec
INSERT INTO announcement_read (id, "userId", "announcementId")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('announcement_id'));

-- name: AnnouncementTakeBack :exec
UPDATE announcement SET "isActive" = FALSE
WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id');

-- name: AnnouncementUnread :many
SELECT a.*
FROM announcement a
WHERE a."isActive" = TRUE
  AND (a."autoArchiveAt" IS NULL OR a."autoArchiveAt" > now())
  AND a.silence = FALSE
  AND (a."userId" = sqlc.arg('user_id') OR a."userId" IS NULL)
  AND (a."forExistingUsers" = FALSE OR a.id > sqlc.arg('user_id'))
  AND NOT EXISTS (
    SELECT 1 FROM announcement_read r
    WHERE r."announcementId" = a.id AND r."userId" = sqlc.arg('user_id')
  );

-- name: AnnouncementReadCounts :many
SELECT "announcementId", count(*)
FROM announcement_read
WHERE "announcementId" = ANY(sqlc.arg('ids')::varchar[])
GROUP BY "announcementId";

-- The list of the accounts.
--
-- An announcement of the instance is listed beside the announcements of the
-- account, and an announcement that is archived is not shown. The list walks
-- down the identifiers unless the caller names the oldest end of it.

-- name: AnnouncementList :many
SELECT * FROM announcement
WHERE (CASE WHEN sqlc.narg('user_id')::text IS NULL THEN "userId" IS NULL
            ELSE ("userId" = sqlc.narg('user_id') OR "userId" IS NULL) END)
  AND (CASE WHEN sqlc.arg('active')::boolean
            THEN "isActive" = TRUE AND ("autoArchiveAt" IS NULL OR "autoArchiveAt" > sqlc.arg('now'))
            ELSE ("isActive" = FALSE OR "autoArchiveAt" <= sqlc.arg('now')) END)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: AnnouncementListAsc :many
SELECT * FROM announcement
WHERE (CASE WHEN sqlc.narg('user_id')::text IS NULL THEN "userId" IS NULL
            ELSE ("userId" = sqlc.narg('user_id') OR "userId" IS NULL) END)
  AND (CASE WHEN sqlc.arg('active')::boolean
            THEN "isActive" = TRUE AND ("autoArchiveAt" IS NULL OR "autoArchiveAt" > sqlc.arg('now'))
            ELSE ("isActive" = FALSE OR "autoArchiveAt" <= sqlc.arg('now')) END)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: AnnouncementAdminList :many
SELECT * FROM announcement
WHERE (sqlc.arg('status')::text = 'all'
    OR (sqlc.arg('status')::text = 'active' AND "isActive" = TRUE
        AND ("autoArchiveAt" IS NULL OR "autoArchiveAt" > sqlc.arg('now')))
    OR (sqlc.arg('status')::text = 'archived'
        AND ("isActive" = FALSE OR "autoArchiveAt" <= sqlc.arg('now'))))
  AND (CASE WHEN sqlc.narg('user_id')::text IS NULL THEN "userId" IS NULL
            ELSE "userId" = sqlc.narg('user_id') END)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: AnnouncementAdminListAsc :many
SELECT * FROM announcement
WHERE (sqlc.arg('status')::text = 'all'
    OR (sqlc.arg('status')::text = 'active' AND "isActive" = TRUE
        AND ("autoArchiveAt" IS NULL OR "autoArchiveAt" > sqlc.arg('now')))
    OR (sqlc.arg('status')::text = 'archived'
        AND ("isActive" = FALSE OR "autoArchiveAt" <= sqlc.arg('now'))))
  AND (CASE WHEN sqlc.narg('user_id')::text IS NULL THEN "userId" IS NULL
            ELSE "userId" = sqlc.narg('user_id') END)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');
