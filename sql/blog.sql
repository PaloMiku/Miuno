-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The posts of Miuno Blog.
--
-- The queries of the blog keep the three rules of the domain apart: a post
-- of an account is read and written by that account alone, a published post
-- of the visibility of the public lists is read by anyone, and a post that
-- is not published is read by its author alone. The lists that anyone reads
-- name the public state and the public visibility in the query rather than
-- filtering the rows in Go, so a draft or an unlisted post cannot reach a
-- list through a caller that forgot a condition.

-- name: BlogPostCreate :one
INSERT INTO blog_post (
    id,
    "userId",
    slug,
    title,
    summary,
    content,
    "coverUrl",
    visibility,
    state,
    tags,
    "readingMinutes",
    "contentVersion",
    "createdAt",
    "updatedAt"
) VALUES (
    sqlc.arg('id'),
    sqlc.arg('user_id'),
    sqlc.arg('slug'),
    sqlc.arg('title'),
    sqlc.arg('summary'),
    sqlc.arg('content'),
    sqlc.narg('cover_url')::varchar,
    sqlc.arg('visibility'),
    'draft',
    sqlc.arg('tags')::varchar[],
    sqlc.arg('reading_minutes'),
    1,
    sqlc.arg('now'),
    sqlc.arg('now')
)
RETURNING *;

-- name: BlogPostUpdate :one
UPDATE blog_post SET
    title = sqlc.arg('title'),
    summary = sqlc.arg('summary'),
    content = sqlc.arg('content'),
    "coverUrl" = sqlc.narg('cover_url')::varchar,
    visibility = sqlc.arg('visibility'),
    tags = sqlc.arg('tags')::varchar[],
    "readingMinutes" = sqlc.arg('reading_minutes'),
    "contentVersion" = "contentVersion" + 1,
    "updatedAt" = sqlc.arg('now')
WHERE id = sqlc.arg('id')
  AND "userId" = sqlc.arg('user_id')
  AND "contentVersion" = sqlc.arg('version')
RETURNING *;

-- name: BlogPostDelete :execrows
DELETE FROM blog_post
WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id');

-- name: BlogPostShowByID :one
SELECT * FROM blog_post WHERE id = sqlc.arg('id');

-- name: BlogPostLock :one
SELECT * FROM blog_post WHERE id = sqlc.arg('id') FOR UPDATE;

-- name: BlogPostShowBySlug :one
SELECT * FROM blog_post WHERE slug = sqlc.arg('slug');

-- name: BlogPostUpsertRemote :exec
INSERT INTO blog_post (
    id, "userId", slug, title, summary, content, "coverUrl", visibility, state,
    tags, "readingMinutes", "contentVersion", "publishedAt", "createdAt", "updatedAt", "remoteUri", "remoteUrl"
) VALUES (
    sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('slug'), sqlc.arg('title'), sqlc.arg('summary'),
    sqlc.arg('content'), sqlc.narg('cover_url')::varchar, sqlc.arg('visibility'), 'published',
    sqlc.arg('tags')::varchar[], sqlc.arg('reading_minutes'), 1, sqlc.arg('published_at'),
    sqlc.arg('published_at'), sqlc.arg('updated_at'), sqlc.arg('remote_uri'), sqlc.arg('remote_url')
)
ON CONFLICT ("remoteUri") DO UPDATE SET
    title = EXCLUDED.title, summary = EXCLUDED.summary, content = EXCLUDED.content,
    "coverUrl" = EXCLUDED."coverUrl", visibility = EXCLUDED.visibility, state = 'published',
    tags = EXCLUDED.tags, "readingMinutes" = EXCLUDED."readingMinutes",
    "contentVersion" = blog_post."contentVersion" + 1, "updatedAt" = EXCLUDED."updatedAt",
    "remoteUrl" = EXCLUDED."remoteUrl"
WHERE blog_post."userId" = EXCLUDED."userId" AND NOT blog_post."remoteDeleted"
  AND blog_post."updatedAt" < EXCLUDED."updatedAt";

-- name: BlogPostHideRemote :exec
UPDATE blog_post SET state = 'archived', "updatedAt" = sqlc.arg('updated_at')
WHERE "remoteUri" = sqlc.arg('remote_uri') AND "userId" = sqlc.arg('user_id')
  AND NOT "remoteDeleted" AND "updatedAt" < sqlc.arg('updated_at');

-- name: BlogPostDeleteRemote :exec
UPDATE blog_post SET state = 'archived', "remoteDeleted" = true
WHERE "remoteUri" = sqlc.arg('remote_uri') AND "userId" = sqlc.arg('user_id');

-- name: BlogRemoteTombstoneCreate :exec
INSERT INTO blog_remote_tombstone (uri, "userId")
VALUES (sqlc.arg('uri'), sqlc.arg('user_id')) ON CONFLICT DO NOTHING;

-- name: BlogRemoteTombstoneExists :one
SELECT EXISTS (SELECT 1 FROM blog_remote_tombstone WHERE uri = sqlc.arg('uri') AND "userId" = sqlc.arg('user_id'));

-- name: BlogRemoteIsArticle :one
SELECT EXISTS (SELECT 1 FROM blog_post WHERE "remoteUri" = sqlc.arg('uri') AND "userId" = sqlc.arg('user_id'));

-- name: BlogRemoteLock :exec
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg('uri')::text || ':' || sqlc.arg('user_id')::text, 0));

-- name: BlogPostPublish :one
UPDATE blog_post SET
    state = 'published',
    "publishedAt" = CASE WHEN state = 'published' THEN "publishedAt" ELSE sqlc.arg('now') END,
    "outboxId" = sqlc.arg('outbox_id'),
    "updatedAt" = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id')
RETURNING *;

-- name: BlogPostUnpublish :one
UPDATE blog_post SET
    state = 'draft',
    "publishedAt" = NULL,
    pinned = false,
    "updatedAt" = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id')
RETURNING *;

-- name: BlogPostArchive :one
UPDATE blog_post SET
    state = 'archived',
    pinned = false,
    "updatedAt" = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id')
RETURNING *;

-- name: BlogPostUnpinOfAuthor :exec
UPDATE blog_post SET pinned = false
WHERE "userId" = sqlc.arg('user_id') AND pinned = true;

-- name: BlogPostSetPinned :one
UPDATE blog_post SET pinned = sqlc.arg('pinned'), "updatedAt" = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id') AND state = 'published'
RETURNING *;

-- name: BlogFederationEventCreate :exec
INSERT INTO blog_federation_event ("postId", kind, payload)
VALUES (sqlc.arg('post_id'), sqlc.arg('kind'), sqlc.arg('payload'));

-- name: BlogFederationEventClaim :one
WITH next_event AS (
    SELECT e.id FROM blog_federation_event e
    WHERE (e."leaseUntil" IS NULL OR e."leaseUntil" < sqlc.arg('now'))
      AND NOT EXISTS (
          SELECT 1 FROM blog_federation_event older
          WHERE older."postId" = e."postId" AND older.id < e.id
      )
    ORDER BY e.id
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
UPDATE blog_federation_event e
SET "leaseToken" = sqlc.arg('lease_token'), "leaseUntil" = sqlc.arg('lease_until')
FROM next_event
WHERE e.id = next_event.id
RETURNING e.*;

-- name: BlogFederationEventAck :execrows
DELETE FROM blog_federation_event WHERE id = sqlc.arg('id') AND "leaseToken" = sqlc.arg('lease_token');

-- name: BlogFederationEventRelease :execrows
UPDATE blog_federation_event SET "leaseToken" = NULL, "leaseUntil" = sqlc.arg('retry_at')
WHERE id = sqlc.arg('id') AND "leaseToken" = sqlc.arg('lease_token');

-- name: BlogPostListPublished :many
SELECT
    id,
    "userId",
    slug,
    title,
    summary,
    "coverUrl",
    visibility,
    state,
    tags,
    pinned,
    "readingMinutes",
    "contentVersion",
    "publishedAt",
    "createdAt",
    "updatedAt"
    , "remoteUrl"
FROM blog_post
WHERE state = 'published'
  AND visibility = 'public'
  AND EXISTS (SELECT 1 FROM "user" u WHERE u.id = blog_post."userId" AND NOT u."isSuspended" AND NOT u."isDeleted")
  AND (sqlc.narg('author_id')::varchar IS NULL OR "userId" = sqlc.narg('author_id')::varchar)
  AND (sqlc.narg('tag')::varchar IS NULL OR sqlc.narg('tag')::varchar = ANY(tags))
  AND (
    sqlc.narg('query')::text IS NULL
    OR title ILIKE '%' || sqlc.narg('query')::text || '%'
    OR summary ILIKE '%' || sqlc.narg('query')::text || '%'
  )
ORDER BY pinned DESC, "publishedAt" DESC, id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: BlogPostListFollowing :many
SELECT
    p.id,
    p."userId",
    p.slug,
    p.title,
    p.summary,
    p."coverUrl",
    p.visibility,
    p.state,
    p.tags,
    p.pinned,
    p."readingMinutes",
    p."contentVersion",
    p."publishedAt",
    p."createdAt",
    p."updatedAt"
    , p."remoteUrl"
FROM blog_post p
JOIN following f ON f."followeeId" = p."userId" AND f."followerId" = sqlc.arg('me_id')
WHERE p.state = 'published'
  AND p.visibility = 'public'
  AND EXISTS (SELECT 1 FROM "user" u WHERE u.id = p."userId" AND NOT u."isSuspended" AND NOT u."isDeleted")
  AND (sqlc.narg('tag')::varchar IS NULL OR sqlc.narg('tag')::varchar = ANY(p.tags))
  AND (
    sqlc.narg('query')::text IS NULL
    OR p.title ILIKE '%' || sqlc.narg('query')::text || '%'
    OR p.summary ILIKE '%' || sqlc.narg('query')::text || '%'
  )
ORDER BY p."publishedAt" DESC, p.id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: BlogPostListMine :many
SELECT
    id,
    "userId",
    slug,
    title,
    summary,
    "coverUrl",
    visibility,
    state,
    tags,
    pinned,
    "readingMinutes",
    "contentVersion",
    "publishedAt",
    "createdAt",
    "updatedAt"
    , "remoteUrl"
FROM blog_post
WHERE "userId" = sqlc.arg('user_id')
  AND (sqlc.narg('state')::varchar IS NULL OR state = sqlc.narg('state')::varchar)
  AND (
    sqlc.narg('query')::text IS NULL
    OR title ILIKE '%' || sqlc.narg('query')::text || '%'
    OR summary ILIKE '%' || sqlc.narg('query')::text || '%'
  )
ORDER BY "updatedAt" DESC, id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: BlogPostPinnedOfAuthor :one
SELECT * FROM blog_post
WHERE "userId" = sqlc.arg('user_id')
  AND state = 'published'
  AND visibility = 'public'
  AND EXISTS (SELECT 1 FROM "user" u WHERE u.id = blog_post."userId" AND NOT u."isSuspended" AND NOT u."isDeleted")
  AND pinned = true
ORDER BY "publishedAt" DESC
LIMIT 1;

-- name: BlogPostCountOfAuthor :one
SELECT count(*)::int AS count FROM blog_post
WHERE "userId" = sqlc.arg('user_id')
  AND state = 'published'
  AND visibility = 'public'
  AND EXISTS (SELECT 1 FROM "user" u WHERE u.id = blog_post."userId" AND NOT u."isSuspended" AND NOT u."isDeleted");

-- name: BlogPostOutboxPage :many
SELECT * FROM blog_post
WHERE "userId" = sqlc.arg('user_id') AND "remoteUri" IS NULL
  AND state = 'published' AND visibility = 'public' AND "outboxId" IS NOT NULL
  AND (sqlc.narg('since_id')::text IS NULL OR "outboxId" > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR "outboxId" < sqlc.narg('until_id')::text)
ORDER BY CASE WHEN sqlc.narg('since_id')::text IS NOT NULL THEN "outboxId" END ASC,
         CASE WHEN sqlc.narg('since_id')::text IS NULL THEN "outboxId" END DESC
LIMIT sqlc.arg('limit');

-- name: BlogPostOutboxCount :one
SELECT count(*)::int FROM blog_post
WHERE "userId" = sqlc.arg('user_id') AND "remoteUri" IS NULL
  AND state = 'published' AND visibility = 'public';

-- name: BlogPostTagsPublic :many
SELECT t.tag::varchar AS tag, count(*)::int AS count
FROM blog_post p
CROSS JOIN LATERAL unnest(p.tags) AS t(tag)
WHERE p.state = 'published' AND p.visibility = 'public'
  AND EXISTS (SELECT 1 FROM "user" u WHERE u.id = p."userId" AND NOT u."isSuspended" AND NOT u."isDeleted")
GROUP BY t.tag
ORDER BY count(*) DESC, t.tag ASC
LIMIT sqlc.arg('limit');

-- name: BlogPostTagsOfAuthor :many
SELECT t.tag::varchar AS tag, count(*)::int AS count
FROM blog_post p
CROSS JOIN LATERAL unnest(p.tags) AS t(tag)
WHERE p."userId" = sqlc.arg('user_id') AND p.state = 'published' AND p.visibility = 'public'
  AND EXISTS (SELECT 1 FROM "user" u WHERE u.id = p."userId" AND NOT u."isSuspended" AND NOT u."isDeleted")
GROUP BY t.tag
ORDER BY count(*) DESC, t.tag ASC
LIMIT sqlc.arg('limit');

-- name: BlogAuthorByID :one
SELECT
    u.id,
    u.username,
    u.name,
    u.host,
    u."avatarUrl",
    p.description
FROM "user" u
LEFT JOIN user_profile p ON p."userId" = u.id
WHERE u.id = sqlc.arg('user_id') AND NOT u."isSuspended" AND NOT u."isDeleted";

-- name: BlogAuthorByUsername :one
SELECT
    u.id,
    u.username,
    u.name,
    u.host,
    u."avatarUrl",
    p.description
FROM "user" u
LEFT JOIN user_profile p ON p."userId" = u.id
WHERE u."usernameLower" = sqlc.arg('username_lower') AND u.host IS NULL AND NOT u."isSuspended" AND NOT u."isDeleted";

-- name: BlogPostSetTimelineNote :exec
UPDATE blog_post SET "timelineNoteId" = sqlc.narg('timeline_note_id')::varchar
WHERE id = sqlc.arg('id');
