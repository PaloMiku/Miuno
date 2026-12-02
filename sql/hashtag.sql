-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The hashtags of the instance.
--
-- The upstream implementation lives in
-- packages/backend/src/core/HashtagService.ts. The list of the hashtags is
-- ordered by one of six counts, and each of them is ordered in the two
-- ways: the sort of the caller names the count and the way of it, and
-- every way is a query of its own.
--
-- The names of the hashtags are found by a pattern, and the wildcards of
-- the pattern of the caller are taken off the words of it.

-- name: HashtagOfName :one
SELECT * FROM hashtag WHERE name = sqlc.arg('name');

-- name: HashtagSearch :many
SELECT hashtag.name FROM hashtag
WHERE hashtag.name LIKE sqlc.arg('pattern')
  AND (NOT sqlc.arg('mentioned_only')::boolean OR hashtag."mentionedUsersCount" != 0)
ORDER BY hashtag."mentionedLocalUsersCount" DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: UserHostOf :one
SELECT host FROM "user" WHERE id = sqlc.arg('id');

-- name: HashtagListMentionedUsersPlus :many
SELECT * FROM hashtag
WHERE (NOT sqlc.arg('attached_to_user')::boolean OR hashtag."attachedUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_local_user')::boolean OR hashtag."attachedLocalUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_remote_user')::boolean OR hashtag."attachedRemoteUsersCount" != 0)
  AND (NOT sqlc.arg('mentioned_only')::boolean OR hashtag."mentionedUsersCount" != 0)
ORDER BY hashtag."mentionedUsersCount" DESC
LIMIT sqlc.arg('limit');

-- name: HashtagListMentionedUsersMinus :many
SELECT * FROM hashtag
WHERE (NOT sqlc.arg('attached_to_user')::boolean OR hashtag."attachedUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_local_user')::boolean OR hashtag."attachedLocalUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_remote_user')::boolean OR hashtag."attachedRemoteUsersCount" != 0)
  AND (NOT sqlc.arg('mentioned_only')::boolean OR hashtag."mentionedUsersCount" != 0)
ORDER BY hashtag."mentionedUsersCount" ASC
LIMIT sqlc.arg('limit');

-- name: HashtagListMentionedLocalUsersPlus :many
SELECT * FROM hashtag
WHERE (NOT sqlc.arg('attached_to_user')::boolean OR hashtag."attachedUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_local_user')::boolean OR hashtag."attachedLocalUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_remote_user')::boolean OR hashtag."attachedRemoteUsersCount" != 0)
  AND (NOT sqlc.arg('mentioned_only')::boolean OR hashtag."mentionedUsersCount" != 0)
ORDER BY hashtag."mentionedLocalUsersCount" DESC
LIMIT sqlc.arg('limit');

-- name: HashtagListMentionedLocalUsersMinus :many
SELECT * FROM hashtag
WHERE (NOT sqlc.arg('attached_to_user')::boolean OR hashtag."attachedUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_local_user')::boolean OR hashtag."attachedLocalUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_remote_user')::boolean OR hashtag."attachedRemoteUsersCount" != 0)
  AND (NOT sqlc.arg('mentioned_only')::boolean OR hashtag."mentionedUsersCount" != 0)
ORDER BY hashtag."mentionedLocalUsersCount" ASC
LIMIT sqlc.arg('limit');

-- name: HashtagListMentionedRemoteUsersPlus :many
SELECT * FROM hashtag
WHERE (NOT sqlc.arg('attached_to_user')::boolean OR hashtag."attachedUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_local_user')::boolean OR hashtag."attachedLocalUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_remote_user')::boolean OR hashtag."attachedRemoteUsersCount" != 0)
  AND (NOT sqlc.arg('mentioned_only')::boolean OR hashtag."mentionedUsersCount" != 0)
ORDER BY hashtag."mentionedRemoteUsersCount" DESC
LIMIT sqlc.arg('limit');

-- name: HashtagListMentionedRemoteUsersMinus :many
SELECT * FROM hashtag
WHERE (NOT sqlc.arg('attached_to_user')::boolean OR hashtag."attachedUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_local_user')::boolean OR hashtag."attachedLocalUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_remote_user')::boolean OR hashtag."attachedRemoteUsersCount" != 0)
  AND (NOT sqlc.arg('mentioned_only')::boolean OR hashtag."mentionedUsersCount" != 0)
ORDER BY hashtag."mentionedRemoteUsersCount" ASC
LIMIT sqlc.arg('limit');

-- name: HashtagListAttachedUsersPlus :many
SELECT * FROM hashtag
WHERE (NOT sqlc.arg('attached_to_user')::boolean OR hashtag."attachedUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_local_user')::boolean OR hashtag."attachedLocalUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_remote_user')::boolean OR hashtag."attachedRemoteUsersCount" != 0)
  AND (NOT sqlc.arg('mentioned_only')::boolean OR hashtag."mentionedUsersCount" != 0)
ORDER BY hashtag."attachedUsersCount" DESC
LIMIT sqlc.arg('limit');

-- name: HashtagListAttachedUsersMinus :many
SELECT * FROM hashtag
WHERE (NOT sqlc.arg('attached_to_user')::boolean OR hashtag."attachedUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_local_user')::boolean OR hashtag."attachedLocalUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_remote_user')::boolean OR hashtag."attachedRemoteUsersCount" != 0)
  AND (NOT sqlc.arg('mentioned_only')::boolean OR hashtag."mentionedUsersCount" != 0)
ORDER BY hashtag."attachedUsersCount" ASC
LIMIT sqlc.arg('limit');

-- name: HashtagListAttachedLocalUsersPlus :many
SELECT * FROM hashtag
WHERE (NOT sqlc.arg('attached_to_user')::boolean OR hashtag."attachedUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_local_user')::boolean OR hashtag."attachedLocalUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_remote_user')::boolean OR hashtag."attachedRemoteUsersCount" != 0)
  AND (NOT sqlc.arg('mentioned_only')::boolean OR hashtag."mentionedUsersCount" != 0)
ORDER BY hashtag."attachedLocalUsersCount" DESC
LIMIT sqlc.arg('limit');

-- name: HashtagListAttachedLocalUsersMinus :many
SELECT * FROM hashtag
WHERE (NOT sqlc.arg('attached_to_user')::boolean OR hashtag."attachedUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_local_user')::boolean OR hashtag."attachedLocalUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_remote_user')::boolean OR hashtag."attachedRemoteUsersCount" != 0)
  AND (NOT sqlc.arg('mentioned_only')::boolean OR hashtag."mentionedUsersCount" != 0)
ORDER BY hashtag."attachedLocalUsersCount" ASC
LIMIT sqlc.arg('limit');

-- name: HashtagListAttachedRemoteUsersPlus :many
SELECT * FROM hashtag
WHERE (NOT sqlc.arg('attached_to_user')::boolean OR hashtag."attachedUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_local_user')::boolean OR hashtag."attachedLocalUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_remote_user')::boolean OR hashtag."attachedRemoteUsersCount" != 0)
  AND (NOT sqlc.arg('mentioned_only')::boolean OR hashtag."mentionedUsersCount" != 0)
ORDER BY hashtag."attachedRemoteUsersCount" DESC
LIMIT sqlc.arg('limit');

-- name: HashtagListAttachedRemoteUsersMinus :many
SELECT * FROM hashtag
WHERE (NOT sqlc.arg('attached_to_user')::boolean OR hashtag."attachedUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_local_user')::boolean OR hashtag."attachedLocalUsersCount" != 0)
  AND (NOT sqlc.arg('attached_to_remote_user')::boolean OR hashtag."attachedRemoteUsersCount" != 0)
  AND (NOT sqlc.arg('mentioned_only')::boolean OR hashtag."mentionedUsersCount" != 0)
ORDER BY hashtag."attachedRemoteUsersCount" ASC
LIMIT sqlc.arg('limit');

-- name: HashtagUserListFollowerPlus :many
SELECT * FROM "user"
WHERE "user".tags @> ARRAY[sqlc.arg('tag')::varchar]
  AND "user"."isSuspended" = FALSE
  AND (NOT sqlc.arg('alive')::boolean OR "user"."updatedAt" > sqlc.arg('recent')::timestamptz)
  AND (sqlc.narg('origin')::text IS NULL
       OR (sqlc.narg('origin')::text = 'local' AND "user".host IS NULL)
       OR (sqlc.narg('origin')::text = 'remote' AND "user".host IS NOT NULL))
ORDER BY "user"."followersCount" DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: HashtagUserListFollowerMinus :many
SELECT * FROM "user"
WHERE "user".tags @> ARRAY[sqlc.arg('tag')::varchar]
  AND "user"."isSuspended" = FALSE
  AND (NOT sqlc.arg('alive')::boolean OR "user"."updatedAt" > sqlc.arg('recent')::timestamptz)
  AND (sqlc.narg('origin')::text IS NULL
       OR (sqlc.narg('origin')::text = 'local' AND "user".host IS NULL)
       OR (sqlc.narg('origin')::text = 'remote' AND "user".host IS NOT NULL))
ORDER BY "user"."followersCount" ASC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: HashtagUserListCreatedAtPlus :many
SELECT * FROM "user"
WHERE "user".tags @> ARRAY[sqlc.arg('tag')::varchar]
  AND "user"."isSuspended" = FALSE
  AND (NOT sqlc.arg('alive')::boolean OR "user"."updatedAt" > sqlc.arg('recent')::timestamptz)
  AND (sqlc.narg('origin')::text IS NULL
       OR (sqlc.narg('origin')::text = 'local' AND "user".host IS NULL)
       OR (sqlc.narg('origin')::text = 'remote' AND "user".host IS NOT NULL))
ORDER BY "user".id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: HashtagUserListCreatedAtMinus :many
SELECT * FROM "user"
WHERE "user".tags @> ARRAY[sqlc.arg('tag')::varchar]
  AND "user"."isSuspended" = FALSE
  AND (NOT sqlc.arg('alive')::boolean OR "user"."updatedAt" > sqlc.arg('recent')::timestamptz)
  AND (sqlc.narg('origin')::text IS NULL
       OR (sqlc.narg('origin')::text = 'local' AND "user".host IS NULL)
       OR (sqlc.narg('origin')::text = 'remote' AND "user".host IS NOT NULL))
ORDER BY "user".id ASC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: HashtagUserListUpdatedAtPlus :many
SELECT * FROM "user"
WHERE "user".tags @> ARRAY[sqlc.arg('tag')::varchar]
  AND "user"."isSuspended" = FALSE
  AND (NOT sqlc.arg('alive')::boolean OR "user"."updatedAt" > sqlc.arg('recent')::timestamptz)
  AND (sqlc.narg('origin')::text IS NULL
       OR (sqlc.narg('origin')::text = 'local' AND "user".host IS NULL)
       OR (sqlc.narg('origin')::text = 'remote' AND "user".host IS NOT NULL))
ORDER BY "user"."updatedAt" DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: HashtagUserListUpdatedAtMinus :many
SELECT * FROM "user"
WHERE "user".tags @> ARRAY[sqlc.arg('tag')::varchar]
  AND "user"."isSuspended" = FALSE
  AND (NOT sqlc.arg('alive')::boolean OR "user"."updatedAt" > sqlc.arg('recent')::timestamptz)
  AND (sqlc.narg('origin')::text IS NULL
       OR (sqlc.narg('origin')::text = 'local' AND "user".host IS NULL)
       OR (sqlc.narg('origin')::text = 'remote' AND "user".host IS NOT NULL))
ORDER BY "user"."updatedAt" ASC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: HashtagIncrementLocal :exec
INSERT INTO hashtag (id, name, "mentionedUserIds", "mentionedUsersCount",
                     "mentionedLocalUserIds", "mentionedLocalUsersCount")
VALUES (sqlc.arg('id'), sqlc.arg('name'), ARRAY[sqlc.arg('user_id')::varchar], 1,
        ARRAY[sqlc.arg('user_id')::varchar], 1)
ON CONFLICT (name) DO UPDATE SET
  "mentionedUserIds" = CASE
    WHEN NOT (hashtag."mentionedUserIds" @> ARRAY[sqlc.arg('user_id')::varchar])
    THEN array_append(hashtag."mentionedUserIds", sqlc.arg('user_id')::varchar)
    ELSE hashtag."mentionedUserIds" END,
  "mentionedUsersCount" = CASE
    WHEN NOT (hashtag."mentionedUserIds" @> ARRAY[sqlc.arg('user_id')::varchar])
    THEN hashtag."mentionedUsersCount" + 1
    ELSE hashtag."mentionedUsersCount" END,
  "mentionedLocalUserIds" = CASE
    WHEN NOT (hashtag."mentionedLocalUserIds" @> ARRAY[sqlc.arg('user_id')::varchar])
    THEN array_append(hashtag."mentionedLocalUserIds", sqlc.arg('user_id')::varchar)
    ELSE hashtag."mentionedLocalUserIds" END,
  "mentionedLocalUsersCount" = CASE
    WHEN NOT (hashtag."mentionedLocalUserIds" @> ARRAY[sqlc.arg('user_id')::varchar])
    THEN hashtag."mentionedLocalUsersCount" + 1
    ELSE hashtag."mentionedLocalUsersCount" END;

-- name: HashtagIncrementRemote :exec
INSERT INTO hashtag (id, name, "mentionedUserIds", "mentionedUsersCount",
                     "mentionedRemoteUserIds", "mentionedRemoteUsersCount")
VALUES (sqlc.arg('id'), sqlc.arg('name'), ARRAY[sqlc.arg('user_id')::varchar], 1,
        ARRAY[sqlc.arg('user_id')::varchar], 1)
ON CONFLICT (name) DO UPDATE SET
  "mentionedUserIds" = CASE
    WHEN NOT (hashtag."mentionedUserIds" @> ARRAY[sqlc.arg('user_id')::varchar])
    THEN array_append(hashtag."mentionedUserIds", sqlc.arg('user_id')::varchar)
    ELSE hashtag."mentionedUserIds" END,
  "mentionedUsersCount" = CASE
    WHEN NOT (hashtag."mentionedUserIds" @> ARRAY[sqlc.arg('user_id')::varchar])
    THEN hashtag."mentionedUsersCount" + 1
    ELSE hashtag."mentionedUsersCount" END,
  "mentionedRemoteUserIds" = CASE
    WHEN NOT (hashtag."mentionedRemoteUserIds" @> ARRAY[sqlc.arg('user_id')::varchar])
    THEN array_append(hashtag."mentionedRemoteUserIds", sqlc.arg('user_id')::varchar)
    ELSE hashtag."mentionedRemoteUserIds" END,
  "mentionedRemoteUsersCount" = CASE
    WHEN NOT (hashtag."mentionedRemoteUserIds" @> ARRAY[sqlc.arg('user_id')::varchar])
    THEN hashtag."mentionedRemoteUsersCount" + 1
    ELSE hashtag."mentionedRemoteUsersCount" END;

-- name: HashtagAttachUser :exec
--
-- The profile of an account counts it at the hashtags of its description.
INSERT INTO hashtag (id, name, "attachedUserIds", "attachedUsersCount",
                     "attachedLocalUserIds", "attachedLocalUsersCount")
VALUES (sqlc.arg('id'), sqlc.arg('name'), ARRAY[sqlc.arg('user_id')::varchar], 1,
        ARRAY[sqlc.arg('user_id')::varchar], 1)
ON CONFLICT (name) DO UPDATE SET
  "attachedUserIds" = CASE
    WHEN NOT (hashtag."attachedUserIds" @> ARRAY[sqlc.arg('user_id')::varchar])
    THEN array_append(hashtag."attachedUserIds", sqlc.arg('user_id')::varchar)
    ELSE hashtag."attachedUserIds" END,
  "attachedUsersCount" = CASE
    WHEN NOT (hashtag."attachedUserIds" @> ARRAY[sqlc.arg('user_id')::varchar])
    THEN hashtag."attachedUsersCount" + 1
    ELSE hashtag."attachedUsersCount" END,
  "attachedLocalUserIds" = CASE
    WHEN NOT (hashtag."attachedLocalUserIds" @> ARRAY[sqlc.arg('user_id')::varchar])
    THEN array_append(hashtag."attachedLocalUserIds", sqlc.arg('user_id')::varchar)
    ELSE hashtag."attachedLocalUserIds" END,
  "attachedLocalUsersCount" = CASE
    WHEN NOT (hashtag."attachedLocalUserIds" @> ARRAY[sqlc.arg('user_id')::varchar])
    THEN hashtag."attachedLocalUsersCount" + 1
    ELSE hashtag."attachedLocalUsersCount" END;

-- name: HashtagDetachUser :exec
UPDATE hashtag SET
  "attachedUserIds" = array_remove("attachedUserIds", sqlc.arg('user_id')::varchar),
  "attachedUsersCount" = CASE
    WHEN ("attachedUserIds" @> ARRAY[sqlc.arg('user_id')::varchar]) THEN "attachedUsersCount" - 1
    ELSE "attachedUsersCount" END,
  "attachedLocalUserIds" = array_remove("attachedLocalUserIds", sqlc.arg('user_id')::varchar),
  "attachedLocalUsersCount" = CASE
    WHEN ("attachedLocalUserIds" @> ARRAY[sqlc.arg('user_id')::varchar]) THEN "attachedLocalUsersCount" - 1
    ELSE "attachedLocalUsersCount" END
WHERE name = sqlc.arg('name');
