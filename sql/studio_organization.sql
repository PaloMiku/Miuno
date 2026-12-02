-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Author-scoped data access for Studio organization. Callers must authorize
-- the author and coordinate writes with the S1 publication visibility rules.

-- name: CreateProjectRow :one
INSERT INTO studio_project (id, owner_id, title, description)
VALUES (sqlc.arg('id'), sqlc.arg('owner_id'), sqlc.arg('title'), sqlc.arg('description'))
RETURNING *;

-- name: GetProjectRow :one
SELECT * FROM studio_project
WHERE studio_project.id = sqlc.arg('id') AND studio_project.owner_id = sqlc.arg('owner_id')
  AND studio_project.deleted_at IS NULL AND EXISTS (
    SELECT 1 FROM "user" u
    WHERE u.id = studio_project.owner_id AND u.host IS NULL AND NOT u."isDeleted" AND NOT u."isSuspended"
);

-- name: ListProjectRows :many
SELECT * FROM studio_project
WHERE studio_project.owner_id = sqlc.arg('owner_id') AND studio_project.deleted_at IS NULL AND EXISTS (
    SELECT 1 FROM "user" u
    WHERE u.id = studio_project.owner_id AND u.host IS NULL AND NOT u."isDeleted" AND NOT u."isSuspended"
)
  AND (sqlc.narg('before_created_at')::timestamptz IS NULL
       OR (studio_project.created_at, studio_project.id) < (sqlc.narg('before_created_at')::timestamptz, sqlc.narg('before_id')::varchar))
ORDER BY studio_project.created_at DESC, studio_project.id DESC
LIMIT sqlc.arg('page_size');

-- name: CreateCollectionRow :one
INSERT INTO studio_collection (id, project_id, owner_id, title, description, position)
SELECT sqlc.arg('id'), p.id, p.owner_id, sqlc.arg('title'), sqlc.arg('description'), sqlc.arg('position')
FROM studio_project p
WHERE p.id = sqlc.arg('project_id') AND p.owner_id = sqlc.arg('owner_id') AND p.deleted_at IS NULL
RETURNING *;

-- name: GetCollectionRows :many
SELECT c.* FROM studio_collection c
JOIN studio_project p ON p.id = c.project_id AND p.owner_id = c.owner_id
WHERE c.project_id = sqlc.arg('project_id') AND c.owner_id = sqlc.arg('owner_id') AND p.deleted_at IS NULL
  AND c.position > sqlc.arg('after_position')
ORDER BY c.position
LIMIT sqlc.arg('page_size');

-- name: CreateCollectionEntryRow :one
INSERT INTO studio_collection_entry (content_id, collection_id, project_id, owner_id, position)
SELECT d.id, c.id, c.project_id, c.owner_id, sqlc.arg('position')
FROM studio_collection c
JOIN studio_project p ON p.id = c.project_id AND p.owner_id = c.owner_id
JOIN studio_content d ON d.id = sqlc.arg('content_id') AND d.owner_id = c.owner_id
WHERE c.id = sqlc.arg('collection_id') AND c.project_id = sqlc.arg('project_id')
  AND c.owner_id = sqlc.arg('owner_id') AND p.deleted_at IS NULL AND d.deleted_at IS NULL
  AND d.kind = 'document'
RETURNING *;

-- name: GetCollectionEntryRows :many
SELECT e.* FROM studio_collection_entry e
JOIN studio_project p ON p.id = e.project_id AND p.owner_id = e.owner_id
JOIN studio_content d ON d.id = e.content_id AND d.owner_id = e.owner_id
WHERE e.collection_id = sqlc.arg('collection_id') AND e.project_id = sqlc.arg('project_id')
  AND e.owner_id = sqlc.arg('owner_id') AND p.deleted_at IS NULL AND d.deleted_at IS NULL
  AND e.position > sqlc.arg('after_position')
ORDER BY e.position
LIMIT sqlc.arg('page_size');

-- name: GetEntryByContentID :one
SELECT e.* FROM studio_collection_entry e
JOIN studio_project p ON p.id = e.project_id AND p.owner_id = e.owner_id
JOIN studio_content d ON d.id = e.content_id AND d.owner_id = e.owner_id
WHERE e.content_id = sqlc.arg('content_id') AND e.owner_id = sqlc.arg('owner_id')
  AND p.deleted_at IS NULL AND d.deleted_at IS NULL;

-- name: StudioClaimOrganizationWrite :execrows
INSERT INTO studio_organization_request (owner_id, operation, request_id, request_hash)
VALUES ($1, $2, $3, $4)
ON CONFLICT (owner_id, operation, request_id) DO NOTHING;

-- name: StudioOrganizationWriteOf :one
SELECT request_hash, response FROM studio_organization_request
WHERE owner_id = $1 AND operation = $2 AND request_id = $3;

-- name: StudioCompleteOrganizationWrite :exec
UPDATE studio_organization_request SET response = $4
WHERE owner_id = $1 AND operation = $2 AND request_id = $3;

-- name: StudioLockProject :one
SELECT * FROM studio_project
WHERE id = $1 AND owner_id = $2
FOR UPDATE;

-- name: StudioUpdateProject :exec
UPDATE studio_project SET title = $2, description = $3, status = $4, serial_state = $5
WHERE id = $1;

-- name: StudioAdvanceOrganization :one
UPDATE studio_project
SET organization_version = organization_version + 1,
    public_index_version = public_index_version + sqlc.arg('public_increment')::bigint,
    updated_at = clock_timestamp()
WHERE id = sqlc.arg('id')
RETURNING organization_version, public_index_version;

-- name: StudioAdvancePublicIndex :exec
UPDATE studio_project SET public_index_version = public_index_version + 1 WHERE id = $1;

-- name: StudioLookupChapterProject :one
SELECT project_id FROM studio_collection_entry
WHERE content_id = $1 AND owner_id = $2;

-- name: StudioProjectHasPublishedChapters :one
SELECT EXISTS (
    SELECT 1 FROM studio_collection v
    JOIN studio_collection_entry e ON e.collection_id = v.id
    JOIN studio_content c ON c.id = e.content_id
    WHERE v.project_id = $1 AND c.deleted_at IS NULL AND c.active_publication_id IS NOT NULL
);

-- name: StudioVolumeHasPublishedChapters :one
SELECT EXISTS (
    SELECT 1 FROM studio_collection_entry e JOIN studio_content c ON c.id = e.content_id
    WHERE e.collection_id = $1 AND c.deleted_at IS NULL AND c.active_publication_id IS NOT NULL
);

-- name: StudioGetVolume :one
SELECT * FROM studio_collection WHERE id = $1 AND project_id = $2 AND owner_id = $3;

-- name: StudioUpdateVolume :exec
UPDATE studio_collection SET title = $2, description = $3, updated_at = clock_timestamp()
WHERE id = $1;

-- name: StudioVolumeOrderWindow :many
SELECT window_rows.id, window_rows.position FROM (
    (SELECT l.id, l.position FROM studio_collection l
     WHERE l.project_id = sqlc.arg('project_id') AND l.id <> sqlc.arg('exclude_id')
       AND l.position <= COALESCE(sqlc.narg('pivot')::bigint - 1, 9223372036854775807)
     ORDER BY l.position DESC LIMIT sqlc.arg('window_size'))
    UNION ALL
    (SELECT r.id, r.position FROM studio_collection r
     WHERE r.project_id = sqlc.arg('project_id') AND r.id <> sqlc.arg('exclude_id')
       AND r.position >= sqlc.narg('pivot')::bigint
     ORDER BY r.position LIMIT sqlc.arg('window_size'))
) AS window_rows ORDER BY position;

-- name: StudioChapterOrderWindow :many
SELECT window_rows.content_id, window_rows.position FROM (
    (SELECT l.content_id, l.position FROM studio_collection_entry l
     WHERE l.collection_id = sqlc.arg('collection_id') AND l.content_id <> sqlc.arg('exclude_id')
       AND l.position <= COALESCE(sqlc.narg('pivot')::bigint - 1, 9223372036854775807)
     ORDER BY l.position DESC LIMIT sqlc.arg('window_size'))
    UNION ALL
    (SELECT r.content_id, r.position FROM studio_collection_entry r
     WHERE r.collection_id = sqlc.arg('collection_id') AND r.content_id <> sqlc.arg('exclude_id')
       AND r.position >= sqlc.narg('pivot')::bigint
     ORDER BY r.position LIMIT sqlc.arg('window_size'))
) AS window_rows ORDER BY position;

-- name: StudioDeferOrderConstraints :exec
SET CONSTRAINTS ALL DEFERRED;

-- name: StudioWriteVolumeRanks :exec
UPDATE studio_collection AS v
SET position = ranks.position
FROM (SELECT unnest(sqlc.arg('volume_ids')::varchar[]) AS id, unnest(sqlc.arg('positions')::bigint[]) AS position) AS ranks
WHERE v.id = ranks.id AND v.project_id = sqlc.arg('project_id');

-- name: StudioWriteChapterRanks :exec
UPDATE studio_collection_entry AS e
SET position = ranks.position
FROM (SELECT unnest(sqlc.arg('content_ids')::varchar[]) AS id, unnest(sqlc.arg('positions')::bigint[]) AS position) AS ranks
WHERE e.content_id = ranks.id AND e.collection_id = sqlc.arg('collection_id');

-- name: StudioMoveChapterEntry :exec
UPDATE studio_collection_entry SET collection_id = $3, position = $4
WHERE content_id = $1 AND project_id = $2;

-- name: StudioDeleteChapterEntry :exec
DELETE FROM studio_collection_entry WHERE content_id = $1 AND project_id = $2;

-- name: StudioChapterBatch :many
SELECT e.content_id, e.position, (c.active_publication_id IS NOT NULL)::boolean AS published
FROM studio_collection_entry e JOIN studio_content c ON c.id = e.content_id
WHERE e.collection_id = sqlc.arg('collection_id') AND e.content_id = ANY(sqlc.arg('content_ids')::varchar[])
  AND c.deleted_at IS NULL
ORDER BY e.position;

-- name: StudioChapterRangeCount :one
SELECT count(*) FROM studio_collection_entry
WHERE collection_id = $1 AND position BETWEEN sqlc.arg('first_position')::bigint AND sqlc.arg('last_position')::bigint;

-- name: StudioChapterPublished :one
SELECT (active_publication_id IS NOT NULL)::boolean AS published FROM studio_content WHERE id = $1 AND deleted_at IS NULL;

-- name: StudioPublishedVolumesCrossed :one
SELECT EXISTS (
    SELECT 1 FROM studio_collection v
    WHERE v.project_id = sqlc.arg('project_id') AND v.id <> sqlc.arg('exclude_id')
      AND v.position BETWEEN sqlc.arg('first_position')::bigint AND sqlc.arg('last_position')::bigint
      AND EXISTS (
          SELECT 1 FROM studio_collection_entry e JOIN studio_content c ON c.id = e.content_id
          WHERE e.collection_id = v.id AND c.deleted_at IS NULL AND c.active_publication_id IS NOT NULL
      )
);
