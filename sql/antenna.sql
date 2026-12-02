-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The antennas of the accounts of the instance.
--
-- The upstream implementation lives in
-- packages/backend/src/core/AntennaService.ts, which pushes every note into
-- the timelines of the antennas it matches. This port reads the notes of an
-- antenna from the notes of the instance instead, the way it reads every
-- other timeline (see the package of the timeline), so the table holds the
-- antenna alone and the notes are chosen by the statement below.
--
-- The statement keeps the notes the antenna watches and the notes the owner
-- may read: the visibility rules, the muting and the blocking of the owner
-- are the ones of the timeline of a list of accounts.

-- name: AntennaCreate :one
INSERT INTO antenna (
    id, "userId", name, src, "userListId", keywords, "excludeKeywords", users,
    "caseSensitive", "localOnly", "excludeBots", "withReplies", "withFile",
    "excludeNotesInSensitiveChannel", "lastUsedAt", "isActive"
) VALUES (
    sqlc.arg('id')::text,
    sqlc.arg('user_id')::text,
    sqlc.arg('name')::text,
    sqlc.arg('src')::antenna_src_enum,
    sqlc.narg('user_list_id')::text,
    sqlc.arg('keywords')::jsonb,
    sqlc.arg('exclude_keywords')::jsonb,
    sqlc.arg('users')::text[],
    sqlc.arg('case_sensitive')::boolean,
    sqlc.arg('local_only')::boolean,
    sqlc.arg('exclude_bots')::boolean,
    sqlc.arg('with_replies')::boolean,
    sqlc.arg('with_file')::boolean,
    sqlc.arg('exclude_sensitive_channel')::boolean,
    now(),
    TRUE
)
RETURNING *;

-- name: AntennaFindOfOwner :one
SELECT * FROM antenna
WHERE id = sqlc.arg('id')::text AND "userId" = sqlc.arg('user_id')::text;

-- name: AntennaListOfOwner :many
SELECT * FROM antenna
WHERE "userId" = sqlc.arg('user_id')::text
ORDER BY id DESC;

-- name: AntennaCountOfOwner :one
SELECT count(*) FROM antenna WHERE "userId" = sqlc.arg('user_id')::text;

-- name: AntennaUpdate :exec
UPDATE antenna SET
    name = sqlc.arg('name')::text,
    src = sqlc.arg('src')::antenna_src_enum,
    "userListId" = sqlc.narg('user_list_id')::text,
    keywords = sqlc.arg('keywords')::jsonb,
    "excludeKeywords" = sqlc.arg('exclude_keywords')::jsonb,
    users = sqlc.arg('users')::text[],
    "caseSensitive" = sqlc.arg('case_sensitive')::boolean,
    "localOnly" = sqlc.arg('local_only')::boolean,
    "excludeBots" = sqlc.arg('exclude_bots')::boolean,
    "withReplies" = sqlc.arg('with_replies')::boolean,
    "withFile" = sqlc.arg('with_file')::boolean,
    "excludeNotesInSensitiveChannel" = sqlc.arg('exclude_sensitive_channel')::boolean,
    "isActive" = TRUE,
    "lastUsedAt" = now()
WHERE id = sqlc.arg('id')::text AND "userId" = sqlc.arg('user_id')::text;

-- name: AntennaDelete :exec
DELETE FROM antenna
WHERE id = sqlc.arg('id')::text AND "userId" = sqlc.arg('user_id')::text;

-- The read of the notes of an antenna marks it as used, which the upstream
-- endpoint does before it answers the page.
-- name: AntennaTouch :exec
UPDATE antenna SET "isActive" = TRUE, "lastUsedAt" = now()
WHERE id = sqlc.arg('id')::text AND "userId" = sqlc.arg('user_id')::text;

-- The notes of an antenna.
--
-- The antenna watches the notes that came after it was made, which is the
-- rule of the upstream backend: a note enters the timeline of an antenna when
-- it is written, so an antenna never answers the notes of the past.
--
-- The source decides which accounts the antenna watches: `list` watches the
-- members of the list, `users` watches the accounts the antenna names and
-- `users_blacklist` watches every other account, and `home`, `all` and an
-- antenna of no source watch the whole instance. The keywords, the file rule
-- and the flags narrow the notes of those accounts, and the last group of the
-- statement repeats the rules of the timeline of a list of accounts, so that a
-- note the owner may not read is left out here the way it is left out there.
--
-- The accounts of the antenna are stored as an acct (with the host of a remote
-- account and without the host of a local one), so the statement compares them
-- with the acct of the author, built with the host of this instance: the
-- upstream backend compares the same full form.
--
-- The direction is a statement of its own for the reason the package of the
-- timeline writes down: a CASE over the direction cannot use the order of a
-- page, and the second page of an antenna is where the difference is felt.
-- name: AntennaTimeline :many
SELECT note.*
FROM note
CROSS JOIN antenna
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE antenna.id = sqlc.arg('antenna_id')::text
  AND note.id > antenna.id
  AND (antenna."withReplies" OR note."replyId" IS NULL)
  AND (antenna.src <> 'users' OR EXISTS (
    SELECT 1 FROM "user" AS author
    WHERE author.id = note."userId"
      AND lower(author.username || '@' || coalesce(author.host, sqlc.arg('local_host')::text)) = ANY(sqlc.arg('users')::text[])
  ))
  AND (antenna.src <> 'users_blacklist' OR NOT EXISTS (
    SELECT 1 FROM "user" AS author
    WHERE author.id = note."userId"
      AND lower(author.username || '@' || coalesce(author.host, sqlc.arg('local_host')::text)) = ANY(sqlc.arg('users')::text[])
  ))
  AND (antenna.src <> 'list' OR (antenna."userListId" IS NOT NULL AND EXISTS (
    SELECT 1 FROM user_list_membership AS membership
    WHERE membership."userListId" = antenna."userListId" AND membership."userId" = note."userId"
  )))
  AND (NOT antenna."excludeBots" OR NOT EXISTS (
    SELECT 1 FROM "user" AS author WHERE author.id = note."userId" AND author."isBot" = TRUE
  ))
  AND (NOT antenna."excludeNotesInSensitiveChannel" OR note."channelId" IS NULL OR NOT EXISTS (
    SELECT 1 FROM channel WHERE channel.id = note."channelId" AND channel."isSensitive" = TRUE
  ))
  AND (NOT antenna."localOnly" OR note."userHost" IS NULL)
  AND (NOT antenna."withFile" OR note."fileIds" <> '{}'::character varying[])
  AND (
    NOT EXISTS (
      SELECT 1 FROM jsonb_array_elements(antenna.keywords) AS grp
      WHERE EXISTS (SELECT 1 FROM jsonb_array_elements_text(grp) AS kw WHERE kw <> '')
    )
    OR (
      (note.text IS NOT NULL OR note.cw IS NOT NULL)
      AND EXISTS (
        SELECT 1 FROM jsonb_array_elements(antenna.keywords) AS grp
        WHERE EXISTS (SELECT 1 FROM jsonb_array_elements_text(grp) AS kw WHERE kw <> '')
          AND NOT EXISTS (
            SELECT 1 FROM jsonb_array_elements_text(grp) AS kw
            WHERE kw <> '' AND strpos(
              CASE WHEN antenna."caseSensitive"
                THEN coalesce(note.text, '') || chr(10) || coalesce(note.cw, '')
                ELSE lower(coalesce(note.text, '') || chr(10) || coalesce(note.cw, ''))
              END,
              CASE WHEN antenna."caseSensitive" THEN kw ELSE lower(kw) END
            ) = 0
          )
      )
    )
  )
  AND NOT (
    EXISTS (
      SELECT 1 FROM jsonb_array_elements(antenna."excludeKeywords") AS grp
      WHERE EXISTS (SELECT 1 FROM jsonb_array_elements_text(grp) AS kw WHERE kw <> '')
    )
    AND (
      (note.text IS NULL AND note.cw IS NULL)
      OR EXISTS (
        SELECT 1 FROM jsonb_array_elements(antenna."excludeKeywords") AS grp
        WHERE EXISTS (SELECT 1 FROM jsonb_array_elements_text(grp) AS kw WHERE kw <> '')
          AND NOT EXISTS (
            SELECT 1 FROM jsonb_array_elements_text(grp) AS kw
            WHERE kw <> '' AND strpos(
              CASE WHEN antenna."caseSensitive"
                THEN coalesce(note.text, '') || chr(10) || coalesce(note.cw, '')
                ELSE lower(coalesce(note.text, '') || chr(10) || coalesce(note.cw, ''))
              END,
              CASE WHEN antenna."caseSensitive" THEN kw ELSE lower(kw) END
            ) = 0
          )
      )
    )
  )
  AND (
    note.visibility IN ('public', 'home')
    OR note."userId" = antenna."userId"
    OR antenna."userId" = ANY(note."visibleUserIds")
    OR antenna."userId" = ANY(note.mentions)
    OR (note.visibility = 'followers' AND (
      note."userId" IN (SELECT "followeeId" FROM following WHERE "followerId" = antenna."userId")
      OR note."replyUserId" = antenna."userId"
    ))
  )
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."userId" AND u."isSuspended" = TRUE)
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."replyUserId" AND u."isSuspended" = TRUE)
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = renote."userId" AND u."isSuspended" = TRUE)
  AND (
    (note."userId" IS NULL OR note."userId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = antenna."userId"))
    AND (note."replyUserId" IS NULL OR note."replyUserId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = antenna."userId"))
    AND (note."renoteUserId" IS NULL OR note."renoteUserId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = antenna."userId"))
    AND (renote."userId" IS NULL OR renote."userId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = antenna."userId"))
    AND (note."userId" IS NULL OR note."userId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = antenna."userId"))
    AND (note."replyUserId" IS NULL OR note."replyUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = antenna."userId"))
    AND (note."renoteUserId" IS NULL OR note."renoteUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = antenna."userId"))
    AND (renote."userId" IS NULL OR renote."userId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = antenna."userId"))
    AND (renote."replyUserId" IS NULL OR renote."replyUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = antenna."userId"))
    AND (renote."renoteUserId" IS NULL OR renote."renoteUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = antenna."userId"))
  )
  AND (
    (note."renoteId" IS NOT NULL AND note.text IS NULL AND note."userId" NOT IN (SELECT "muteeId" FROM renote_muting WHERE "muterId" = antenna."userId"))
    OR note."renoteId" IS NULL
    OR note.text IS NOT NULL
  )
  AND (note."channelId" IS NULL OR NOT (note."channelId" = ANY(sqlc.arg('muted_channels')::text[])))
  AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
  AND (sqlc.narg('since_id')::text IS NULL OR note.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR note.id < sqlc.narg('until_id')::text)
ORDER BY note.id DESC
LIMIT sqlc.arg('limit');

-- name: AntennaTimelineAscending :many
SELECT note.*
FROM note
CROSS JOIN antenna
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE antenna.id = sqlc.arg('antenna_id')::text
  AND note.id > antenna.id
  AND (antenna."withReplies" OR note."replyId" IS NULL)
  AND (antenna.src <> 'users' OR EXISTS (
    SELECT 1 FROM "user" AS author
    WHERE author.id = note."userId"
      AND lower(author.username || '@' || coalesce(author.host, sqlc.arg('local_host')::text)) = ANY(sqlc.arg('users')::text[])
  ))
  AND (antenna.src <> 'users_blacklist' OR NOT EXISTS (
    SELECT 1 FROM "user" AS author
    WHERE author.id = note."userId"
      AND lower(author.username || '@' || coalesce(author.host, sqlc.arg('local_host')::text)) = ANY(sqlc.arg('users')::text[])
  ))
  AND (antenna.src <> 'list' OR (antenna."userListId" IS NOT NULL AND EXISTS (
    SELECT 1 FROM user_list_membership AS membership
    WHERE membership."userListId" = antenna."userListId" AND membership."userId" = note."userId"
  )))
  AND (NOT antenna."excludeBots" OR NOT EXISTS (
    SELECT 1 FROM "user" AS author WHERE author.id = note."userId" AND author."isBot" = TRUE
  ))
  AND (NOT antenna."excludeNotesInSensitiveChannel" OR note."channelId" IS NULL OR NOT EXISTS (
    SELECT 1 FROM channel WHERE channel.id = note."channelId" AND channel."isSensitive" = TRUE
  ))
  AND (NOT antenna."localOnly" OR note."userHost" IS NULL)
  AND (NOT antenna."withFile" OR note."fileIds" <> '{}'::character varying[])
  AND (
    NOT EXISTS (
      SELECT 1 FROM jsonb_array_elements(antenna.keywords) AS grp
      WHERE EXISTS (SELECT 1 FROM jsonb_array_elements_text(grp) AS kw WHERE kw <> '')
    )
    OR (
      (note.text IS NOT NULL OR note.cw IS NOT NULL)
      AND EXISTS (
        SELECT 1 FROM jsonb_array_elements(antenna.keywords) AS grp
        WHERE EXISTS (SELECT 1 FROM jsonb_array_elements_text(grp) AS kw WHERE kw <> '')
          AND NOT EXISTS (
            SELECT 1 FROM jsonb_array_elements_text(grp) AS kw
            WHERE kw <> '' AND strpos(
              CASE WHEN antenna."caseSensitive"
                THEN coalesce(note.text, '') || chr(10) || coalesce(note.cw, '')
                ELSE lower(coalesce(note.text, '') || chr(10) || coalesce(note.cw, ''))
              END,
              CASE WHEN antenna."caseSensitive" THEN kw ELSE lower(kw) END
            ) = 0
          )
      )
    )
  )
  AND NOT (
    EXISTS (
      SELECT 1 FROM jsonb_array_elements(antenna."excludeKeywords") AS grp
      WHERE EXISTS (SELECT 1 FROM jsonb_array_elements_text(grp) AS kw WHERE kw <> '')
    )
    AND (
      (note.text IS NULL AND note.cw IS NULL)
      OR EXISTS (
        SELECT 1 FROM jsonb_array_elements(antenna."excludeKeywords") AS grp
        WHERE EXISTS (SELECT 1 FROM jsonb_array_elements_text(grp) AS kw WHERE kw <> '')
          AND NOT EXISTS (
            SELECT 1 FROM jsonb_array_elements_text(grp) AS kw
            WHERE kw <> '' AND strpos(
              CASE WHEN antenna."caseSensitive"
                THEN coalesce(note.text, '') || chr(10) || coalesce(note.cw, '')
                ELSE lower(coalesce(note.text, '') || chr(10) || coalesce(note.cw, ''))
              END,
              CASE WHEN antenna."caseSensitive" THEN kw ELSE lower(kw) END
            ) = 0
          )
      )
    )
  )
  AND (
    note.visibility IN ('public', 'home')
    OR note."userId" = antenna."userId"
    OR antenna."userId" = ANY(note."visibleUserIds")
    OR antenna."userId" = ANY(note."mentions")
    OR (note.visibility = 'followers' AND (
      note."userId" IN (SELECT "followeeId" FROM following WHERE "followerId" = antenna."userId")
      OR note."replyUserId" = antenna."userId"
    ))
  )
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."userId" AND u."isSuspended" = TRUE)
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."replyUserId" AND u."isSuspended" = TRUE)
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = renote."userId" AND u."isSuspended" = TRUE)
  AND (
    (note."userId" IS NULL OR note."userId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = antenna."userId"))
    AND (note."replyUserId" IS NULL OR note."replyUserId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = antenna."userId"))
    AND (note."renoteUserId" IS NULL OR note."renoteUserId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = antenna."userId"))
    AND (renote."userId" IS NULL OR renote."userId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = antenna."userId"))
    AND (note."userId" IS NULL OR note."userId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = antenna."userId"))
    AND (note."replyUserId" IS NULL OR note."replyUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = antenna."userId"))
    AND (note."renoteUserId" IS NULL OR note."renoteUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = antenna."userId"))
    AND (renote."userId" IS NULL OR renote."userId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = antenna."userId"))
    AND (renote."replyUserId" IS NULL OR renote."replyUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = antenna."userId"))
    AND (renote."renoteUserId" IS NULL OR renote."renoteUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = antenna."userId"))
  )
  AND (
    (note."renoteId" IS NOT NULL AND note.text IS NULL AND note."userId" NOT IN (SELECT "muteeId" FROM renote_muting WHERE "muterId" = antenna."userId"))
    OR note."renoteId" IS NULL
    OR note.text IS NOT NULL
  )
  AND (note."channelId" IS NULL OR NOT (note."channelId" = ANY(sqlc.arg('muted_channels')::text[])))
  AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
  AND (sqlc.narg('since_id')::text IS NULL OR note.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR note.id < sqlc.narg('until_id')::text)
ORDER BY note.id ASC
LIMIT sqlc.arg('limit');
