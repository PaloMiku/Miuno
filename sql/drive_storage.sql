-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

-- name: DriveStorageReserve :exec
INSERT INTO drive_storage (file_id, backend_id, backend_kind, object_keys, public_urls, state)
VALUES (sqlc.arg('file_id'), sqlc.arg('backend_id'), sqlc.arg('backend_kind'),
        sqlc.arg('object_keys'), sqlc.arg('public_urls'), 'writing');

-- name: DriveStorageMakeReady :execrows
UPDATE drive_storage SET state = 'ready'
WHERE file_id = sqlc.arg('file_id') AND state = 'writing';

-- name: DriveStorageOfFile :one
SELECT * FROM drive_storage WHERE file_id = sqlc.arg('file_id');

-- name: DriveStorageOfFileForUpdate :one
-- Retirement reads the location after taking the Drive row, so a reference
-- writer that locked the location and is waiting for the Drive row cannot be
-- overtaken by a retirement that saw no reference.
SELECT * FROM drive_storage WHERE file_id = sqlc.arg('file_id') FOR UPDATE;

-- name: DriveStorageRetainUnknown :exec
INSERT INTO drive_storage (file_id, object_keys, public_urls, state, last_error)
VALUES (sqlc.arg('file_id'), sqlc.arg('object_keys'), sqlc.arg('public_urls'), 'retained', 'unknown_backend')
ON CONFLICT (file_id) DO NOTHING;

-- name: DriveStorageEnqueue :exec
UPDATE drive_storage
SET state = 'pending', next_attempt = now() + make_interval(secs => sqlc.arg('delay_seconds')::integer),
    last_error = NULL, unpublished_compensation = true
WHERE file_id = sqlc.arg('file_id') AND state = 'writing' AND state = sqlc.arg('from_state');

-- name: DriveStorageRetain :exec
UPDATE drive_storage SET state = 'retained', last_error = sqlc.arg('reason')
WHERE file_id = sqlc.arg('file_id') AND state = sqlc.arg('from_state');

-- name: DriveStorageClaim :one
WITH job AS (
    SELECT file_id FROM drive_storage
    WHERE state IN ('pending', 'quarantined') AND next_attempt <= now()
    ORDER BY next_attempt, file_id LIMIT 1 FOR UPDATE SKIP LOCKED
)
UPDATE drive_storage AS storage
SET attempts = storage.attempts + 1, next_attempt = now() + interval '2 minutes'
FROM job WHERE storage.file_id = job.file_id
RETURNING storage.*;

-- name: DriveStorageFinish :exec
UPDATE drive_storage SET state = sqlc.arg('state'), last_error = sqlc.narg('reason'),
    next_attempt = now() + make_interval(secs => sqlc.arg('delay_seconds')::integer)
WHERE file_id = sqlc.arg('file_id') AND state IN ('pending', 'quarantined')
  AND attempts = sqlc.arg('attempt')
  AND sqlc.arg('state')::text IN ('pending', 'retained', 'deleted', 'failed');

-- name: DriveStorageList :many
SELECT * FROM drive_storage
WHERE file_id > sqlc.arg('after_id') AND state = sqlc.arg('state')
ORDER BY file_id LIMIT sqlc.arg('page_size');

-- name: DriveStorageLegacyPage :many
WITH page AS MATERIALIZED (
    SELECT candidate.id FROM drive_file AS candidate WHERE candidate.id > sqlc.arg('after_id')
    ORDER BY candidate.id LIMIT sqlc.arg('page_size')
)
SELECT sqlc.embed(file), location.file_id AS location_file_id
FROM page
JOIN drive_file AS file ON file.id = page.id
LEFT JOIN drive_storage AS location ON location.file_id = file.id
ORDER BY file.id;

-- name: DriveFileForDelete :one
SELECT * FROM drive_file WHERE id = sqlc.arg('id') FOR UPDATE;

-- name: DriveStorageHasReferences :one
SELECT (
    EXISTS (SELECT 1 FROM drive_file
            WHERE drive_file.id <> sqlc.arg('file_id')::varchar
              AND ("accessKey" = ANY(sqlc.arg('object_keys')::varchar[])
               OR "thumbnailAccessKey" = ANY(sqlc.arg('object_keys')::varchar[])
               OR "webpublicAccessKey" = ANY(sqlc.arg('object_keys')::varchar[])
               OR url = ANY(sqlc.arg('public_urls')::varchar[])
               OR "thumbnailUrl" = ANY(sqlc.arg('public_urls')::varchar[])
               OR "webpublicUrl" = ANY(sqlc.arg('public_urls')::varchar[])))
 OR EXISTS (SELECT 1 FROM drive_storage AS other
            WHERE other.file_id <> sqlc.arg('file_id')::varchar
              AND other.object_keys && sqlc.arg('object_keys')::text[])
 OR EXISTS (SELECT 1 FROM note WHERE "fileIds" @> ARRAY[sqlc.arg('file_id')::varchar])
 OR EXISTS (SELECT 1 FROM note_draft WHERE "fileIds" @> ARRAY[sqlc.arg('file_id')::varchar])
 OR EXISTS (SELECT 1 FROM note_edit WHERE "fileIds" @> ARRAY[sqlc.arg('file_id')::varchar])
 OR EXISTS (SELECT 1 FROM gallery_post WHERE "fileIds" @> ARRAY[sqlc.arg('file_id')::varchar])
 OR EXISTS (SELECT 1 FROM chat_message WHERE "fileId" = sqlc.arg('file_id')::varchar)
 OR EXISTS (SELECT 1 FROM page WHERE "eyeCatchingImageId" = sqlc.arg('file_id')::varchar)
 OR EXISTS (SELECT 1 FROM channel WHERE "bannerId" = sqlc.arg('file_id')::varchar)
 OR EXISTS (SELECT 1 FROM ticket_drive_file WHERE "fileId" = sqlc.arg('file_id')::varchar)
 OR EXISTS (SELECT 1 FROM "user" WHERE "avatarId" = sqlc.arg('file_id')::varchar OR "bannerId" = sqlc.arg('file_id')::varchar
             OR "avatarUrl" = ANY(sqlc.arg('public_urls')::varchar[]) OR "bannerUrl" = ANY(sqlc.arg('public_urls')::varchar[]))
 OR EXISTS (SELECT 1 FROM emoji WHERE "originalUrl" = ANY(sqlc.arg('public_urls')::varchar[])
             OR "publicUrl" = ANY(sqlc.arg('public_urls')::varchar[]))
 OR EXISTS (SELECT 1 FROM avatar_decoration WHERE url = ANY(sqlc.arg('public_urls')::varchar[]))
 OR EXISTS (SELECT 1 FROM ad WHERE "imageUrl" = ANY(sqlc.arg('public_urls')::varchar[]))
 OR EXISTS (SELECT 1 FROM blog_post WHERE "coverUrl" = ANY(sqlc.arg('public_urls')::varchar[]))
 OR EXISTS (SELECT 1 FROM announcement WHERE "imageUrl" = ANY(sqlc.arg('public_urls')::varchar[]))
 OR EXISTS (SELECT 1 FROM role WHERE "iconUrl" = ANY(sqlc.arg('public_urls')::varchar[]))
 OR EXISTS (SELECT 1 FROM access_token WHERE "iconUrl" = ANY(sqlc.arg('public_urls')::varchar[]))
 OR EXISTS (SELECT 1 FROM market_item AS item WHERE item."coverUrl" = ANY(sqlc.arg('public_urls')::varchar[])
             OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(
                 CASE WHEN jsonb_typeof(item.images) = 'array' THEN item.images ELSE '[]'::jsonb END
             ) AS image_url WHERE image_url = ANY(sqlc.arg('public_urls')::varchar[])))
 OR EXISTS (SELECT 1 FROM meta WHERE
             "bannerUrl" = ANY(sqlc.arg('public_urls')::varchar[]) OR
             "backgroundImageUrl" = ANY(sqlc.arg('public_urls')::varchar[]) OR
             "iconUrl" = ANY(sqlc.arg('public_urls')::varchar[]) OR
             "logoImageUrl" = ANY(sqlc.arg('public_urls')::varchar[]) OR
             "serverErrorImageUrl" = ANY(sqlc.arg('public_urls')::varchar[]) OR
             "notFoundImageUrl" = ANY(sqlc.arg('public_urls')::varchar[]) OR
             "infoImageUrl" = ANY(sqlc.arg('public_urls')::varchar[]) OR
             "app192IconUrl" = ANY(sqlc.arg('public_urls')::varchar[]) OR
             "app512IconUrl" = ANY(sqlc.arg('public_urls')::varchar[])))::boolean AS referenced;

-- name: DriveStorageRecordVerified :execrows
INSERT INTO drive_storage (file_id, backend_id, backend_kind, object_keys, public_urls, state)
VALUES (sqlc.arg('file_id'), sqlc.arg('backend_id'), sqlc.arg('backend_kind'),
        sqlc.arg('object_keys'), sqlc.arg('public_urls'), 'ready')
ON CONFLICT (file_id) DO NOTHING;

-- name: DriveReferenceLock :exec
SELECT drive_reference_lock(sqlc.arg('file_id')::text);

-- name: DriveReferenceCount :one
SELECT count(*) FROM drive_file_reference WHERE file_id = sqlc.arg('file_id');

-- name: DriveStorageQuarantine :execrows
UPDATE drive_storage
SET state = 'quarantined',
    next_attempt = now() + make_interval(secs => sqlc.arg('delay_seconds')::integer),
    last_error = sqlc.arg('reason')
WHERE file_id = sqlc.arg('file_id') AND state = 'ready';

-- name: DriveStorageRetainStaleWriting :execrows
UPDATE drive_storage
SET state = 'retained', last_error = 'stale_writing'
WHERE state = 'writing'
  AND next_attempt <= now() - make_interval(secs => sqlc.arg('age_seconds')::integer);

-- name: DriveStorageRequeueRetained :execrows
UPDATE drive_storage
SET state = 'pending', attempts = 0, next_attempt = now(), last_error = NULL
WHERE file_id = sqlc.arg('file_id') AND state = 'retained' AND unpublished_compensation
  AND (sqlc.narg('reason')::text IS NULL OR last_error = sqlc.narg('reason')::text);

-- name: DriveStorageReplaceKeys :execrows
UPDATE drive_storage
SET object_keys = sqlc.arg('object_keys'), public_urls = sqlc.arg('public_urls')
WHERE file_id = sqlc.arg('file_id')
  AND state = 'ready'
  AND object_keys = sqlc.arg('old_object_keys')
  AND public_urls = sqlc.arg('old_public_urls');

-- name: DriveFileDerivativesSet :execrows
UPDATE drive_file
SET "thumbnailAccessKey" = sqlc.narg('thumbnail_key'),
    "thumbnailUrl" = sqlc.narg('thumbnail_url'),
    "webpublicAccessKey" = sqlc.narg('webpublic_key'),
    "webpublicUrl" = sqlc.narg('webpublic_url'),
    "webpublicType" = sqlc.narg('webpublic_type')
WHERE id = sqlc.arg('file_id');

-- name: DriveStorageReadyPage :many
SELECT sqlc.embed(file), location.file_id AS location_file_id,
       location.backend_id AS location_backend_id,
       location.backend_kind AS location_backend_kind,
       location.object_keys AS location_object_keys,
       location.public_urls AS location_public_urls,
       location.state AS location_state
FROM drive_storage AS location
JOIN drive_file AS file ON file.id = location.file_id
WHERE location.state = 'ready' AND location.file_id > sqlc.arg('after_id')
ORDER BY location.file_id
LIMIT sqlc.arg('page_size');

-- name: DriveStorageReconcilePage :many
SELECT sqlc.embed(location), file.id AS file_id_of_drive,
       file."accessKey", file."thumbnailAccessKey", file."webpublicAccessKey"
FROM drive_storage AS location
LEFT JOIN drive_file AS file ON file.id = location.file_id
WHERE location.file_id > sqlc.arg('after_id')
ORDER BY location.file_id
LIMIT sqlc.arg('page_size');

-- name: DriveStorageKeyInUse :one
SELECT (
    EXISTS (SELECT 1 FROM drive_file
            WHERE "accessKey" = sqlc.arg('object_key')::text
               OR "thumbnailAccessKey" = sqlc.arg('object_key')::text
               OR "webpublicAccessKey" = sqlc.arg('object_key')::text)
    OR EXISTS (SELECT 1 FROM drive_storage
               WHERE sqlc.arg('object_key')::text = ANY(object_keys))
)::boolean;

-- name: DriveStorageDuplicateKeys :many
SELECT backend_id, object_key, count(*) AS uses
FROM (
    SELECT backend_id, unnest(object_keys) AS object_key
    FROM drive_storage
    WHERE backend_id IS NOT NULL
) AS keys
GROUP BY backend_id, object_key
HAVING count(*) > 1
ORDER BY backend_id, object_key
LIMIT sqlc.arg('page_size');

-- name: DriveFileAndStorageOfKey :one
SELECT sqlc.embed(file), location.file_id AS location_file_id,
       location.backend_id, location.backend_kind, location.object_keys, location.state
FROM drive_file AS file
LEFT JOIN drive_storage AS location ON location.file_id = file.id
WHERE file."accessKey" = sqlc.arg('access_key')::text
   OR file."thumbnailAccessKey" = sqlc.arg('access_key')::text
   OR file."webpublicAccessKey" = sqlc.arg('access_key')::text
LIMIT 1;

-- name: DriveStorageBackendReferenced :one
SELECT EXISTS (
    SELECT 1 FROM drive_storage
    WHERE backend_id = sqlc.arg('backend_id')::text
      AND state <> 'deleted'
)::boolean;

-- name: DriveStorageSettingsLock :one
SELECT id FROM meta ORDER BY id DESC LIMIT 1 FOR UPDATE;

-- name: DriveUploadSessionUserLock :exec
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg('user_id')::text, 0));

-- name: DriveUploadSessionGlobalLock :exec
SELECT pg_advisory_xact_lock(75319840213);

-- name: DriveUploadSessionCapacity :one
SELECT count(*)::bigint AS sessions, COALESCE(sum(expected_size), 0)::bigint AS bytes
FROM drive_upload_session
WHERE user_id = sqlc.arg('user_id')::text
  AND state IN ('uploading', 'completing') AND expires_at > now();

-- name: DriveUploadSessionGlobalCapacity :one
SELECT count(*)::bigint AS sessions, COALESCE(sum(expected_size), 0)::bigint AS bytes
FROM drive_upload_session
WHERE state IN ('uploading', 'completing') AND expires_at > now();

-- name: DriveUploadSessionBackendReferenced :one
SELECT EXISTS (
    SELECT 1 FROM drive_upload_session
    WHERE storage_instance_id = sqlc.arg('storage_instance_id')::text
      AND state IN ('uploading', 'completing') AND expires_at > now()
)::boolean;

-- name: DriveUploadSessionCreate :exec
INSERT INTO drive_upload_session (
    id, user_id, directory, name, storage_purpose, storage_instance_id, expected_size, part_size, total_parts,
    expected_sha256, folder_id, comment, is_sensitive, expires_at
)
VALUES (
    sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('directory'), sqlc.arg('name'), sqlc.arg('storage_purpose'), sqlc.arg('storage_instance_id'),
    sqlc.arg('expected_size'), sqlc.arg('part_size'), sqlc.arg('total_parts'),
    sqlc.arg('expected_sha256'), sqlc.narg('folder_id'), sqlc.narg('comment'),
    sqlc.arg('is_sensitive'), now() + interval '24 hours'
);

-- name: DriveUploadSessionOfUser :one
SELECT * FROM drive_upload_session
WHERE id = sqlc.arg('id') AND user_id = sqlc.arg('user_id');

-- name: DriveUploadPartOfSession :one
SELECT * FROM drive_upload_part
WHERE session_id = sqlc.arg('session_id') AND part_number = sqlc.arg('part_number');

-- name: DriveUploadPartClaim :execrows
INSERT INTO drive_upload_part (session_id, part_number, size, sha256, token, state)
SELECT session.id, sqlc.arg('part_number'), sqlc.arg('size'),
       sqlc.arg('sha256'), sqlc.arg('token'), 'writing'
FROM drive_upload_session AS session
WHERE session.id = sqlc.arg('session_id') AND session.user_id = sqlc.arg('user_id')
  AND session.state = 'uploading' AND session.expires_at > now()
ON CONFLICT (session_id, part_number) DO NOTHING;

-- name: DriveUploadPartTakeStaleClaim :execrows
UPDATE drive_upload_part AS part
SET size = sqlc.arg('size'), sha256 = sqlc.arg('sha256'), token = sqlc.arg('token'),
    state = 'writing', updated_at = now()
WHERE part.session_id = sqlc.arg('session_id') AND part.part_number = sqlc.arg('part_number')
  AND part.state = 'writing' AND part.updated_at <= now() - interval '5 minutes'
  AND EXISTS (
      SELECT 1 FROM drive_upload_session AS session
      WHERE session.id = part.session_id AND session.user_id = sqlc.arg('user_id')
        AND session.state = 'uploading' AND session.expires_at > now()
  );

-- name: DriveUploadPartSetReady :execrows
UPDATE drive_upload_part
SET state = 'ready', updated_at = now()
WHERE session_id = sqlc.arg('session_id') AND part_number = sqlc.arg('part_number')
  AND state = 'writing' AND token = sqlc.arg('token');

-- name: DriveUploadPartReleaseClaim :exec
DELETE FROM drive_upload_part
WHERE session_id = sqlc.arg('session_id') AND part_number = sqlc.arg('part_number')
  AND state = 'writing' AND token = sqlc.arg('token');

-- name: DriveUploadPartRepair :execrows
UPDATE drive_upload_part AS part
SET token = sqlc.arg('new_token'), state = 'writing', updated_at = now()
WHERE part.session_id = sqlc.arg('session_id') AND part.part_number = sqlc.arg('part_number')
  AND part.state = 'ready' AND part.token = sqlc.arg('old_token')
  AND EXISTS (
      SELECT 1 FROM drive_upload_session AS session
      WHERE session.id = part.session_id AND session.user_id = sqlc.arg('user_id')
        AND session.state = 'uploading' AND session.expires_at > now()
  );

-- name: DriveUploadPartsOfSession :many
SELECT * FROM drive_upload_part
WHERE session_id = sqlc.arg('session_id') AND state = 'ready'
ORDER BY part_number;

-- name: DriveUploadSessionTouch :exec
UPDATE drive_upload_session
SET updated_at = now(), expires_at = now() + interval '24 hours'
WHERE id = sqlc.arg('id') AND user_id = sqlc.arg('user_id') AND state = 'uploading';

-- name: DriveUploadSessionClaimComplete :execrows
UPDATE drive_upload_session AS session
SET state = 'completing', completion_token = sqlc.arg('token'),
    updated_at = now(), expires_at = now() + interval '24 hours'
WHERE session.id = sqlc.arg('id') AND session.user_id = sqlc.arg('user_id')
  AND session.expires_at > now()
  AND (session.state = 'uploading' OR
       (session.state = 'completing' AND session.updated_at <= now() - interval '2 minutes'))
  AND (SELECT count(*) FROM drive_upload_part AS part
       WHERE part.session_id = session.id AND part.state = 'ready') = session.total_parts;

-- name: DriveUploadSessionHeartbeat :execrows
UPDATE drive_upload_session
SET updated_at = now(), expires_at = now() + interval '24 hours'
WHERE id = sqlc.arg('id') AND user_id = sqlc.arg('user_id')
  AND state = 'completing' AND completion_token = sqlc.arg('token');

-- name: DriveUploadSessionFinish :execrows
UPDATE drive_upload_session
SET state = 'completed', file_id = sqlc.arg('file_id'), completion_token = NULL,
    updated_at = now(), expires_at = now() + interval '24 hours'
WHERE id = sqlc.arg('id') AND user_id = sqlc.arg('user_id')
  AND state = 'completing' AND completion_token = sqlc.arg('token');

-- name: DriveUploadSessionReleaseComplete :exec
UPDATE drive_upload_session
SET state = 'uploading', completion_token = NULL, updated_at = now(),
    expires_at = now() + interval '24 hours'
WHERE id = sqlc.arg('id') AND user_id = sqlc.arg('user_id')
  AND state = 'completing' AND completion_token = sqlc.arg('token');

-- name: DriveUploadSessionDeleteParts :exec
DELETE FROM drive_upload_part WHERE session_id = sqlc.arg('id');

-- name: DriveUploadSessionCancel :one
UPDATE drive_upload_session
SET state = 'canceled', completion_token = NULL, updated_at = now(), expires_at = now()
WHERE id = sqlc.arg('id') AND user_id = sqlc.arg('user_id')
  AND (state = 'uploading' OR
       (state = 'completing' AND updated_at <= now() - interval '2 minutes'))
RETURNING id, directory;

-- name: DriveUploadSessionExpirePage :many
WITH expired AS (
    SELECT id FROM drive_upload_session
    WHERE state IN ('canceled', 'expired') OR
          (expires_at <= now() AND (state <> 'completing' OR updated_at <= now() - interval '2 minutes'))
    ORDER BY expires_at, id
    LIMIT sqlc.arg('page_size')
    FOR UPDATE SKIP LOCKED
)
UPDATE drive_upload_session AS session
SET state = 'expired', completion_token = NULL, updated_at = now()
FROM expired
WHERE session.id = expired.id
RETURNING session.id, session.directory;

-- name: DriveUploadSessionDeleteExpired :execrows
DELETE FROM drive_upload_session
WHERE id = sqlc.arg('id') AND state IN ('canceled', 'expired');
