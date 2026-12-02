-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

-- name: StudioLockAuthor :one
SELECT id FROM "user"
WHERE id = sqlc.arg('owner_id') AND host IS NULL AND NOT "isDeleted" AND NOT "isSuspended"
FOR SHARE;

-- name: StudioClaimWrite :execrows
INSERT INTO studio_write_request (owner_id, operation, request_id, digest)
VALUES ($1, $2, $3, $4)
ON CONFLICT (owner_id, operation, request_id) DO NOTHING;

-- name: StudioWriteOf :one
SELECT digest, result FROM studio_write_request
WHERE owner_id = $1 AND operation = $2 AND request_id = $3;

-- name: StudioCompleteWrite :exec
UPDATE studio_write_request SET result = $4
WHERE owner_id = $1 AND operation = $2 AND request_id = $3;

-- name: StudioCreateContent :exec
INSERT INTO studio_content (id, owner_id, draft_revision_id)
VALUES ($1, $2, $3);

-- name: StudioCreateRevision :exec
INSERT INTO studio_revision (id, content_id, revision_no, title, summary)
VALUES ($1, $2, $3, $4, $5);

-- name: StudioCreateDocument :exec
INSERT INTO studio_document (revision_id, body)
VALUES ($1, $2);

-- name: StudioLockContent :one
SELECT id, draft_revision_id, active_publication_id, version FROM studio_content
WHERE id = $1 AND owner_id = $2 AND deleted_at IS NULL
FOR UPDATE;

-- name: StudioMoveDraft :exec
UPDATE studio_content
SET draft_revision_id = $2, version = version + 1, updated_at = clock_timestamp()
WHERE id = $1;

-- name: StudioCreatePublication :exec
INSERT INTO studio_publication (id, content_id, revision_id)
VALUES ($1, $2, $3);

-- name: StudioMovePublication :exec
UPDATE studio_content
SET active_publication_id = $2, version = version + 1, updated_at = clock_timestamp()
WHERE id = $1;

-- name: StudioGetDraft :one
SELECT r.title, r.summary, d.body
FROM studio_revision r JOIN studio_document d ON d.revision_id = r.id
WHERE r.id = $1;

-- name: StudioGetWorkspace :one
SELECT c.id, c.kind, c.draft_revision_id, c.active_publication_id, c.version,
       c.updated_at, r.title, r.summary, d.body, d.body_format,
       p.revision_id AS published_revision_id
FROM studio_content c
JOIN "user" u ON u.id = c.owner_id
JOIN studio_revision r ON r.id = c.draft_revision_id
JOIN studio_document d ON d.revision_id = r.id
LEFT JOIN studio_publication p ON p.id = c.active_publication_id AND p.content_id = c.id
WHERE c.id = $1 AND c.owner_id = $2 AND c.deleted_at IS NULL
  AND u.host IS NULL AND NOT u."isDeleted" AND NOT u."isSuspended";

-- name: StudioListOwned :many
SELECT c.id, c.kind, c.draft_revision_id, c.active_publication_id, c.version,
       c.updated_at, r.title, r.summary
FROM studio_content c
JOIN "user" u ON u.id = c.owner_id
JOIN studio_revision r ON r.id = c.draft_revision_id
WHERE c.owner_id = sqlc.arg('owner_id') AND c.deleted_at IS NULL
  AND u.host IS NULL AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND (sqlc.narg('before_updated_at')::timestamptz IS NULL
       OR (c.updated_at, c.id) < (sqlc.narg('before_updated_at')::timestamptz, sqlc.narg('before_id')::varchar))
ORDER BY c.updated_at DESC, c.id DESC
LIMIT sqlc.arg('page_size');

-- name: StudioGetPublication :one
SELECT c.id, c.kind, p.id AS publication_id, p.audience, p.published_at,
       r.title, r.summary, d.body, d.body_format, u.id AS author_id, u.username
FROM studio_content c
JOIN "user" u ON u.id = c.owner_id
JOIN studio_publication p ON p.id = c.active_publication_id
JOIN studio_revision r ON r.id = p.revision_id
JOIN studio_document d ON d.revision_id = r.id
LEFT JOIN studio_collection_entry e ON e.content_id = c.id
LEFT JOIN studio_project project ON project.id = e.project_id AND project.owner_id = e.owner_id
WHERE c.id = $1 AND c.deleted_at IS NULL AND p.audience = 'public'
  AND u.host IS NULL AND NOT u."isDeleted" AND NOT u."isSuspended"
  AND (e.content_id IS NULL OR (project.status = 'public' AND project.deleted_at IS NULL));
