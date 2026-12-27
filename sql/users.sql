-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The accounts of the instance the callers of the API read in lists.
--
-- The upstream implementation lives in
-- packages/backend/src/server/api/endpoints/users.ts and in the endpoints
-- packages/backend/src/server/api/endpoints/users. Only the accounts that
-- may be found by everybody are in the list, and the order of the list
-- follows the sort the caller asked for.

-- name: UserProfileAchievements :one
SELECT achievements FROM user_profile WHERE "userId" = sqlc.arg('user_id');

-- name: UserRecommendation :many
SELECT * FROM "user"
WHERE "user"."isLocked" = FALSE
  AND "user"."isExplorable" = TRUE
  AND "user"."updatedAt" >= now() - interval '7 days'
  AND "user".id != sqlc.arg('me_id')
  AND "user".id NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.arg('me_id'))
  AND "user".id NOT IN (SELECT "blockeeId" FROM blocking WHERE "blockerId" = sqlc.arg('me_id'))
  AND "user".id NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('me_id'))
  AND "user".id NOT IN (SELECT "followeeId" FROM following WHERE "followerId" = sqlc.arg('me_id'))
ORDER BY "followersCount" DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: UserFollowingByBirthday :many
SELECT following."followeeId" AS user_id, get_birthday_date(profile.birthday) AS birthday_date
FROM following
INNER JOIN user_profile profile ON profile."userId" = following."followeeId"
WHERE following."followerId" = sqlc.arg('me_id')
  AND get_birthday_date(profile.birthday) BETWEEN sqlc.arg('begin')::smallint AND sqlc.arg('end')::smallint
ORDER BY get_birthday_date(profile.birthday) ASC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: UserFollowingByBirthdayWrap :many
SELECT following."followeeId" AS user_id, get_birthday_date(profile.birthday) AS birthday_date
FROM following
INNER JOIN user_profile profile ON profile."userId" = following."followeeId"
WHERE following."followerId" = sqlc.arg('me_id')
  AND (get_birthday_date(profile.birthday) BETWEEN sqlc.arg('begin')::smallint AND 1231
    OR get_birthday_date(profile.birthday) BETWEEN 101 AND sqlc.arg('end')::smallint)
ORDER BY CASE WHEN get_birthday_date(profile.birthday) >= sqlc.arg('begin')::smallint
  THEN get_birthday_date(profile.birthday)
  ELSE get_birthday_date(profile.birthday) + 10000 END ASC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: AbuseReportCreate :exec
INSERT INTO abuse_user_report (id, "targetUserId", "targetUserHost", "reporterId", "reporterHost", comment)
VALUES (sqlc.arg('id'), sqlc.arg('target_user_id'), sqlc.arg('target_user_host'), sqlc.arg('reporter_id'), sqlc.arg('reporter_host'), sqlc.arg('comment'));

-- name: UserListExplorable :many
--
-- The list of the accounts of the instance. The origin, the host and the
-- account that reads the list are filters of the caller; the order follows
-- the sort the caller asked for, and an unknown sort lists the identifiers
-- the lowest first.
SELECT u.* FROM "user" AS u
WHERE u."isExplorable" = TRUE
  AND u."isSuspended" = FALSE
  AND (sqlc.narg('origin')::text IS NULL
    OR (sqlc.narg('origin')::text = 'local' AND u.host IS NULL)
    OR (sqlc.narg('origin')::text = 'remote' AND u.host IS NOT NULL))
  AND (sqlc.narg('host')::text IS NULL OR u.host = sqlc.narg('host')::text)
  AND (NOT sqlc.arg('alive')::boolean OR u."updatedAt" > sqlc.arg('alive_since')::timestamptz)
  AND (sqlc.narg('me_id')::text IS NULL OR (
    u.id NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.narg('me_id')::text)
    AND u.id NOT IN (SELECT "blockeeId" FROM blocking WHERE "blockerId" = sqlc.narg('me_id')::text)
    AND u.id NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.narg('me_id')::text)))
  AND (sqlc.arg('sort')::text NOT IN ('+updatedAt', '-updatedAt') OR u."updatedAt" IS NOT NULL)
ORDER BY
  CASE WHEN sqlc.arg('sort')::text = '+follower' THEN u."followersCount" END DESC NULLS LAST,
  CASE WHEN sqlc.arg('sort')::text = '-follower' THEN u."followersCount" END ASC NULLS LAST,
  CASE WHEN sqlc.arg('sort')::text = '+createdAt' THEN u.id END DESC NULLS LAST,
  CASE WHEN sqlc.arg('sort')::text = '-createdAt' THEN u.id END ASC NULLS LAST,
  CASE WHEN sqlc.arg('sort')::text = '+updatedAt' THEN u."updatedAt" END DESC NULLS LAST,
  CASE WHEN sqlc.arg('sort')::text = '-updatedAt' THEN u."updatedAt" END ASC NULLS LAST,
  u.id ASC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: UserRecentReplies :many
--
-- The latest replies of an account, with the visibility of the notes of the
-- instance folded into the query. A visitor is named by a null me_id, and
-- the instance decides whether a visitor sees anything at all.
SELECT note.id, note."replyId"
FROM note
WHERE note."userId" = sqlc.arg('user_id')::text
  AND note."replyId" IS NOT NULL
  AND (
    (sqlc.narg('me_id')::text IS NOT NULL AND (
      note.visibility IN ('public', 'home')
      OR note."userId" = sqlc.narg('me_id')::text
      OR sqlc.narg('me_id')::text = ANY(note."visibleUserIds")
      OR sqlc.narg('me_id')::text = ANY(note.mentions)
      OR (note.visibility = 'followers' AND (
        note."userId" IN (SELECT "followeeId" FROM following WHERE "followerId" = sqlc.narg('me_id')::text)
        OR note."replyUserId" = sqlc.narg('me_id')::text))))
    OR
    (sqlc.narg('me_id')::text IS NULL
      AND NOT sqlc.arg('ugc_none')::boolean
      AND note.visibility IN ('public', 'home'))
  )
ORDER BY note.id DESC
LIMIT 1000;

-- name: UserReplyTargets :many
--
-- The authors of the notes the given notes reply to, with the visibility of
-- the notes folded into the query. The rules are the ones of UserRecentReplies.
SELECT note."userId"
FROM note
WHERE note.id = ANY(sqlc.arg('ids')::text[])
  AND (
    (sqlc.narg('me_id')::text IS NOT NULL AND (
      note.visibility IN ('public', 'home')
      OR note."userId" = sqlc.narg('me_id')::text
      OR sqlc.narg('me_id')::text = ANY(note."visibleUserIds")
      OR sqlc.narg('me_id')::text = ANY(note.mentions)
      OR (note.visibility = 'followers' AND (
        note."userId" IN (SELECT "followeeId" FROM following WHERE "followerId" = sqlc.narg('me_id')::text)
        OR note."replyUserId" = sqlc.narg('me_id')::text))))
    OR
    (sqlc.narg('me_id')::text IS NULL
      AND NOT sqlc.arg('ugc_none')::boolean
      AND note.visibility IN ('public', 'home'))
  );
