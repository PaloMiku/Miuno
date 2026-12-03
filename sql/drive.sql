-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The files of the drive.
--
-- The upstream implementation lives in packages/backend/src/core/DriveService.ts.

-- name: DriveFileOfID :one
SELECT * FROM drive_file WHERE id = sqlc.arg('id');

-- name: DriveFilesOfUserInOrder :many
SELECT * FROM drive_file
WHERE "userId" = sqlc.arg('user_id')::text AND id = ANY(sqlc.arg('ids')::text[])
ORDER BY array_position(sqlc.arg('ids')::text[], id);

-- name: DriveFileOfURL :one
SELECT * FROM drive_file
WHERE url = sqlc.arg('url')::text
  OR "webpublicUrl" = sqlc.arg('url')::text
  OR "thumbnailUrl" = sqlc.arg('url')::text
LIMIT 1;

-- name: DriveFileOfAccessKey :one
SELECT * FROM drive_file
WHERE "accessKey" = sqlc.arg('access_key')::text
  OR "thumbnailAccessKey" = sqlc.arg('access_key')::text
  OR "webpublicAccessKey" = sqlc.arg('access_key')::text
LIMIT 1;

-- name: DriveFileOfHash :one
SELECT * FROM drive_file
WHERE md5 = sqlc.arg('md5')::text AND "userId" = sqlc.arg('user_id')::text
LIMIT 1;

-- name: DriveFileOfDigest :one
SELECT * FROM drive_file
WHERE "userId" = sqlc.arg('user_id')::text AND "isLink" = FALSE
  AND (sha256 = sqlc.arg('sha256')::text OR md5 = sqlc.arg('md5')::text)
ORDER BY CASE WHEN sha256 = sqlc.arg('sha256')::text THEN 0 ELSE 1 END
LIMIT 1;

-- name: DriveFilesOfHash :many
SELECT * FROM drive_file
WHERE md5 = sqlc.arg('md5')::text AND "userId" = sqlc.arg('user_id')::text;

-- name: DriveFilesOfName :many
SELECT * FROM drive_file
WHERE name = sqlc.arg('name')::text
  AND "userId" = sqlc.arg('user_id')::text
  AND "folderId" IS NOT DISTINCT FROM sqlc.narg('folder_id')::text;

-- name: DriveFilesOfIDs :many
SELECT * FROM drive_file WHERE id = ANY(sqlc.arg('ids')::text[]);

-- name: DriveFileCreate :exec
INSERT INTO drive_file (
  id, "userId", md5, sha256, name, type, size, comment, properties,
  "storedInternal", url, "thumbnailUrl", "webpublicUrl", "accessKey",
  "thumbnailAccessKey", "webpublicAccessKey", "folderId", "isSensitive",
  "isLink", blurhash, "webpublicType", "requestHeaders", "requestIp",
  "maybeSensitive", "maybePorn", "userHost", uri, src
) VALUES (
  sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('md5'), sqlc.arg('sha256'), sqlc.arg('name'), sqlc.arg('type'),
  sqlc.arg('size'), sqlc.arg('comment'), sqlc.arg('properties')::jsonb,
  sqlc.arg('stored_internal'), sqlc.arg('url'), sqlc.arg('thumbnail_url'),
  sqlc.arg('webpublic_url'), sqlc.arg('access_key'), sqlc.arg('thumbnail_access_key'),
  sqlc.arg('webpublic_access_key'), sqlc.arg('folder_id'), sqlc.arg('is_sensitive'),
  sqlc.arg('is_link'), sqlc.arg('blurhash'), sqlc.arg('webpublic_type'),
  sqlc.arg('request_headers')::jsonb, sqlc.arg('request_ip'), sqlc.arg('maybe_sensitive'),
  sqlc.arg('maybe_porn'), sqlc.arg('user_host'), sqlc.arg('uri'), sqlc.arg('src')
);

-- name: DriveFileSensitiveSet :exec
UPDATE drive_file SET "isSensitive" = sqlc.arg('is_sensitive')::boolean WHERE id = sqlc.arg('id');

-- name: DriveFileUpdate :exec
UPDATE drive_file SET
  "folderId" = CASE
    WHEN sqlc.arg('set_folder')::boolean THEN sqlc.narg('folder_id')::text
    ELSE "folderId"
  END,
  name = COALESCE(sqlc.narg('name')::text, name),
  "isSensitive" = COALESCE(sqlc.narg('is_sensitive')::boolean, "isSensitive"),
  comment = CASE
    WHEN sqlc.narg('comment')::text IS NOT NULL THEN sqlc.narg('comment')::text
    WHEN sqlc.arg('clear_comment')::boolean THEN NULL
    ELSE comment
  END
WHERE id = sqlc.arg('id');

-- name: DriveFileDelete :exec
DELETE FROM drive_file WHERE id = sqlc.arg('id');

-- name: DriveFileFolderSet :exec
UPDATE drive_file SET "folderId" = sqlc.narg('folder_id')::text
WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id')::text;

-- name: DriveFileUsage :one
SELECT COALESCE(SUM(size), 0)::bigint FROM drive_file
WHERE "userId" = sqlc.arg('user_id')::text AND "isLink" = FALSE;

-- name: DriveFileExists :one
SELECT EXISTS (
  SELECT 1 FROM drive_file
  WHERE md5 = sqlc.arg('md5')::text AND "userId" = sqlc.arg('user_id')::text
);

-- name: DriveFilesOfUser :many
SELECT * FROM drive_file
WHERE "userId" = sqlc.arg('user_id')::text
  AND (sqlc.arg('every_folder')::boolean OR "folderId" IS NOT DISTINCT FROM sqlc.narg('folder_id')::text)
  AND (sqlc.narg('type')::text IS NULL OR type = sqlc.narg('type')::text)
  AND (sqlc.narg('type_like')::text IS NULL OR type LIKE sqlc.narg('type_like')::text)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('sort')::text = 'name' AND sqlc.arg('ascending')::boolean THEN name END ASC,
  CASE WHEN sqlc.arg('sort')::text = 'name' AND NOT sqlc.arg('ascending')::boolean THEN name END DESC,
  CASE WHEN sqlc.arg('sort')::text = 'size' AND sqlc.arg('ascending')::boolean THEN size END ASC,
  CASE WHEN sqlc.arg('sort')::text = 'size' AND NOT sqlc.arg('ascending')::boolean THEN size END DESC,
  CASE WHEN sqlc.arg('sort')::text = 'createdAt' AND sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN sqlc.arg('sort')::text = 'createdAt' AND NOT sqlc.arg('ascending')::boolean THEN id END DESC,
  CASE WHEN sqlc.arg('sort')::text = 'id' AND sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN sqlc.arg('sort')::text = 'id' AND NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: DriveFilesAdmin :many
SELECT * FROM drive_file
WHERE (sqlc.narg('user_id')::text IS NULL OR "userId" = sqlc.narg('user_id')::text)
  AND (sqlc.narg('hostname')::text IS NULL OR "userHost" = sqlc.narg('hostname')::text)
  AND (
    sqlc.arg('origin')::text = ''
    OR (sqlc.arg('origin')::text = 'local' AND "userHost" IS NULL)
    OR (sqlc.arg('origin')::text = 'remote' AND "userHost" IS NOT NULL)
  )
  AND (sqlc.narg('type')::text IS NULL OR type = sqlc.narg('type')::text)
  AND (sqlc.narg('type_like')::text IS NULL OR type LIKE sqlc.narg('type_like')::text)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: DriveFilesOrphanedPage :many
SELECT * FROM drive_file
WHERE "userId" IS NULL
  AND (sqlc.narg('after_id')::text IS NULL OR id > sqlc.narg('after_id')::text)
ORDER BY id
LIMIT sqlc.arg('limit');

-- name: DriveFilesOfUserPage :many
SELECT * FROM drive_file
WHERE "userId" = sqlc.arg('user_id')::text
  AND (sqlc.narg('after_id')::text IS NULL OR id > sqlc.narg('after_id')::text)
ORDER BY id
LIMIT sqlc.arg('limit');

-- name: DriveFilesOfHostPage :many
SELECT * FROM drive_file
WHERE "userHost" = sqlc.arg('host')::text
  AND (sqlc.narg('after_id')::text IS NULL OR id > sqlc.narg('after_id')::text)
ORDER BY id
LIMIT sqlc.arg('limit');

-- name: DriveFilesRemotePage :many
SELECT * FROM drive_file
WHERE "userHost" IS NOT NULL
  AND (sqlc.narg('after_id')::text IS NULL OR id > sqlc.narg('after_id')::text)
ORDER BY id
LIMIT sqlc.arg('limit');

-- name: DriveFolderOfID :one
SELECT * FROM drive_folder WHERE id = sqlc.arg('id');

-- name: DriveFolderOfIDAndUser :one
SELECT * FROM drive_folder WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id')::text;

-- name: DriveFoldersOfName :many
SELECT * FROM drive_folder
WHERE name = sqlc.arg('name')::text
  AND "userId" = sqlc.arg('user_id')::text
  AND "parentId" IS NOT DISTINCT FROM sqlc.narg('parent_id')::text;

-- name: DriveFoldersOfUser :many
SELECT * FROM drive_folder
WHERE "userId" = sqlc.arg('user_id')::text
  AND (sqlc.arg('every_folder')::boolean OR "parentId" IS NOT DISTINCT FROM sqlc.narg('parent_id')::text)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: DriveFolderCreate :exec
INSERT INTO drive_folder (id, name, "userId", "parentId")
VALUES (sqlc.arg('id'), sqlc.arg('name'), sqlc.arg('user_id'), sqlc.arg('parent_id'));

-- name: DriveFolderUpdate :exec
UPDATE drive_folder SET name = sqlc.arg('name')::text, "parentId" = sqlc.narg('parent_id')::text
WHERE id = sqlc.arg('id');

-- name: DriveFolderDelete :exec
DELETE FROM drive_folder WHERE id = sqlc.arg('id');

-- name: DriveFolderChildCount :one
SELECT COUNT(*) FROM drive_folder WHERE "parentId" = sqlc.arg('parent_id')::text;

-- name: DriveFileChildCount :one
SELECT COUNT(*) FROM drive_file WHERE "folderId" = sqlc.arg('folder_id')::text;

-- name: DriveFolderParent :one
SELECT id, "parentId" FROM drive_folder WHERE id = sqlc.arg('id')::text;
