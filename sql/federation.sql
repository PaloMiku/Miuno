-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The accounts, the notes, the keys and the files that the federation reads
-- and writes, the collection of the followers that the federation serves, and
-- the counts of the NodeInfo document.
--
-- The upstream implementation lives in
-- packages/backend/src/core/activitypub/, in
-- packages/backend/src/core/RemoteUserResolveService.ts, in
-- packages/backend/src/core/DeleteAccountService.ts and in
-- packages/backend/src/server/ActivityPubServerService.ts.

-- name: FederationUserOfURI :one
SELECT * FROM "user" WHERE uri = sqlc.arg('uri') LIMIT 1;

-- name: FederationUserOfURIActive :one
SELECT * FROM "user" WHERE uri = sqlc.arg('uri') AND "isDeleted" = FALSE;

-- name: FederationRemoteUserOfURIActive :one
SELECT * FROM "user"
WHERE uri = sqlc.arg('uri') AND host IS NOT NULL AND "isDeleted" = FALSE;

-- name: FederationUserOfIDActive :one
SELECT * FROM "user" WHERE id = sqlc.arg('id') AND "isDeleted" = FALSE;

-- name: FederationLocalUserOfID :one
SELECT * FROM "user" WHERE id = sqlc.arg('id') AND host IS NULL;

-- name: FederationRemoteUserOfID :one
SELECT * FROM "user" WHERE id = sqlc.arg('id') AND host IS NOT NULL;

-- name: FederationRemoteUsersOfIDs :many
SELECT * FROM "user" WHERE id = ANY(sqlc.arg('ids')::text[]) AND host IS NOT NULL;

-- name: FederationUsersStale :many
SELECT * FROM "user"
WHERE host IS NOT NULL
  AND ("lastFetchedAt" IS NULL OR "lastFetchedAt" < now() - interval '24 hours')
ORDER BY "lastFetchedAt" NULLS FIRST
LIMIT sqlc.arg('limit');

-- name: FederationUserMarkFetched :exec
UPDATE "user" SET "lastFetchedAt" = now() WHERE id = sqlc.arg('id');

-- name: FederationUserNotesCountIncrease :exec
UPDATE "user" SET "notesCount" = "notesCount" + 1, "updatedAt" = now()
WHERE id = sqlc.arg('id');

-- name: FederationRemoteUserMarkDeleted :execrows
UPDATE "user" SET "isDeleted" = true
WHERE id = sqlc.arg('id') AND host IS NOT NULL AND "isDeleted" = false;

-- name: FederationUserFollowingsDelete :exec
DELETE FROM following WHERE "followerId" = sqlc.arg('id') OR "followeeId" = sqlc.arg('id');

-- name: FederationUserFollowRequestsDelete :exec
DELETE FROM follow_request WHERE "followerId" = sqlc.arg('id') OR "followeeId" = sqlc.arg('id');

-- name: FederationUserCreate :exec
INSERT INTO "user" (
  id, username, "usernameLower", name, host, inbox, "sharedInbox",
  uri, "followersUri", featured, tags, emojis, "isLocked", "isBot",
  "isCat", "isExplorable", "requireSigninToViewContents",
  "makeNotesFollowersOnlyBefore", "makeNotesHiddenBefore",
  "movedToUri", "alsoKnownAs", "avatarUrl", "bannerUrl",
  "lastFetchedAt", "updatedAt"
) VALUES (
  sqlc.arg('id'), sqlc.arg('username'), sqlc.arg('username_lower'),
  sqlc.narg('name')::text, sqlc.arg('host')::text, sqlc.arg('inbox')::text,
  sqlc.narg('shared_inbox')::text, sqlc.arg('uri')::text,
  sqlc.narg('followers_uri')::text, sqlc.narg('featured')::text,
  sqlc.arg('tags')::varchar[], sqlc.arg('emojis')::varchar[],
  sqlc.arg('is_locked')::boolean, sqlc.arg('is_bot')::boolean,
  sqlc.arg('is_cat')::boolean, COALESCE(sqlc.narg('is_explorable')::boolean, TRUE),
  sqlc.arg('require_signin_to_view_contents')::boolean,
  sqlc.narg('make_notes_followers_only_before')::integer,
  sqlc.narg('make_notes_hidden_before')::integer,
  sqlc.narg('moved_to_uri')::text, sqlc.narg('also_known_as')::text,
  sqlc.narg('avatar_url')::text, sqlc.narg('banner_url')::text,
  now(), now()
);

-- name: FederationUserUpdate :exec
UPDATE "user" SET
  name = sqlc.narg('name')::text,
  inbox = sqlc.arg('inbox')::text,
  "sharedInbox" = sqlc.narg('shared_inbox')::text,
  uri = sqlc.arg('uri')::text,
  "followersUri" = sqlc.narg('followers_uri')::text,
  featured = sqlc.narg('featured')::text,
  tags = sqlc.arg('tags')::varchar[],
  emojis = sqlc.arg('emojis')::varchar[],
  "isLocked" = sqlc.arg('is_locked')::boolean,
  "isBot" = sqlc.arg('is_bot')::boolean,
  "isCat" = sqlc.arg('is_cat')::boolean,
  "isExplorable" = COALESCE(sqlc.narg('is_explorable')::boolean, "isExplorable"),
  "movedToUri" = sqlc.narg('moved_to_uri')::text,
  "alsoKnownAs" = sqlc.narg('also_known_as')::text,
  "avatarUrl" = sqlc.narg('avatar_url')::text,
  "bannerUrl" = sqlc.narg('banner_url')::text,
  "lastFetchedAt" = now(), "updatedAt" = now()
WHERE id = sqlc.arg('id') AND "isDeleted" = FALSE;

-- name: FederationUserProfileCreate :exec
INSERT INTO user_profile (
  "userId", description, "followedMessage", url, fields,
  "followingVisibility", "followersVisibility", birthday, location,
  "userHost", "autoAcceptFollowed"
) VALUES (
  sqlc.arg('user_id'), sqlc.narg('description')::text,
  sqlc.narg('followed_message')::text, sqlc.narg('url')::text,
  sqlc.arg('fields')::jsonb,
  sqlc.arg('following_visibility')::user_profile_followingvisibility_enum,
  sqlc.arg('followers_visibility')::user_profile_followersvisibility_enum,
  sqlc.narg('birthday')::text, sqlc.narg('location')::text,
  sqlc.narg('user_host')::text, TRUE
);

-- name: FederationUserProfileUpdate :exec
UPDATE user_profile SET
  description = sqlc.narg('description')::text,
  "followedMessage" = sqlc.narg('followed_message')::text,
  url = sqlc.narg('url')::text,
  fields = sqlc.arg('fields')::jsonb,
  "followingVisibility" = sqlc.arg('following_visibility')::user_profile_followingvisibility_enum,
  "followersVisibility" = sqlc.arg('followers_visibility')::user_profile_followersvisibility_enum,
  birthday = sqlc.narg('birthday')::text,
  location = sqlc.narg('location')::text
WHERE "userId" = sqlc.arg('user_id');

-- name: FederationUserPublicKeyCreate :exec
INSERT INTO user_publickey ("userId", "keyId", "keyPem")
VALUES (sqlc.arg('user_id'), sqlc.arg('key_id'), sqlc.arg('key_pem'));

-- name: FederationUserPublicKeyUpdate :exec
UPDATE user_publickey SET "keyId" = sqlc.arg('key_id'), "keyPem" = sqlc.arg('key_pem')
WHERE "userId" = sqlc.arg('user_id');

-- name: FederationUserPublicKeyOfUser :one
SELECT "keyId", "keyPem" FROM user_publickey WHERE "userId" = sqlc.arg('user_id');

-- name: FederationUserPublicKeyOfKeyID :one
SELECT "userId", "keyId", "keyPem" FROM user_publickey WHERE "keyId" = sqlc.arg('key_id');

-- name: FederationUserKeypairPublicKeyOfUser :one
SELECT "publicKey" FROM user_keypair WHERE "userId" = sqlc.arg('user_id');

-- name: FederationUserKeypairPrivateKeyOfUser :one
SELECT "privateKey" FROM user_keypair WHERE "userId" = sqlc.arg('user_id');

-- name: FederationNoteOfURI :one
SELECT * FROM note WHERE uri = sqlc.arg('uri');

-- name: FederationNoteReactionOfID :one
SELECT * FROM note_reaction WHERE id = sqlc.arg('id');

-- name: FederationFollowRequestOfID :one
SELECT * FROM follow_request WHERE id = sqlc.arg('id');

-- name: FederationPollVotesSet :exec
UPDATE poll SET votes = sqlc.arg('votes')::integer[] WHERE "noteId" = sqlc.arg('note_id');

-- name: FederationSuspendedHosts :many
SELECT host FROM instance WHERE "suspensionState" <> 'none';

-- name: FederationFollowerInboxes :many
SELECT "followerInbox", "followerSharedInbox"
FROM following
WHERE "followeeId" = sqlc.arg('followee_id') AND "followerHost" IS NOT NULL;

-- name: FederationEmojisOfHostAndNames :many
SELECT * FROM emoji WHERE host = sqlc.arg('host') AND name = ANY(sqlc.arg('names')::varchar[]);

-- name: FederationEmojisOfLocalNames :many
SELECT * FROM emoji WHERE name = ANY(sqlc.arg('names')::varchar[]) AND host IS NULL AND NOT "localOnly";

-- name: FederationEmojiUpdate :exec
--
-- The identifier of the emoji is written only when the caller named one:
-- a document that names no identifier lets the row hold the identifier it
-- already holds, the way the repository of the upstream backend holds the
-- columns the writing names and leaves the ones it does not name alone,
-- and a document that names the nothing that is there lets the row hold
-- nothing.
UPDATE emoji SET
  uri = CASE WHEN sqlc.arg('given_uri')::boolean THEN sqlc.narg('uri')::text ELSE uri END,
  "originalUrl" = sqlc.arg('original_url')::text,
  "publicUrl" = sqlc.arg('public_url')::text,
  "updatedAt" = sqlc.arg('updated_at')::timestamptz,
  license = sqlc.narg('license')::text
WHERE host = sqlc.arg('host') AND name = sqlc.arg('name');

-- name: FederationPinnedNotes :many
SELECT note.*
FROM note
JOIN user_note_pining ON user_note_pining."noteId" = note.id
WHERE user_note_pining."userId" = sqlc.arg('user_id')
ORDER BY user_note_pining.id DESC;

-- name: FederationFollowersOf :many
SELECT
  u.id AS user_id,
  u.host AS host,
  u.uri AS uri,
  following.id AS relation_id
FROM "user" u
JOIN following ON following."followerId" = u.id
WHERE following."followeeId" = sqlc.arg('user_id')
  AND (sqlc.narg('cursor')::text IS NULL OR following.id < sqlc.narg('cursor')::text)
ORDER BY following.id DESC
LIMIT sqlc.arg('limit');

-- name: FederationFollowingOf :many
SELECT
  u.id AS user_id,
  u.host AS host,
  u.uri AS uri,
  following.id AS relation_id
FROM "user" u
JOIN following ON following."followeeId" = u.id
WHERE following."followerId" = sqlc.arg('user_id')
  AND (sqlc.narg('cursor')::text IS NULL OR following.id < sqlc.narg('cursor')::text)
ORDER BY following.id DESC
LIMIT sqlc.arg('limit');

-- name: FederationNotesOfUser :many
SELECT * FROM note
WHERE "userId" = sqlc.arg('user_id')
  AND visibility IN ('public', 'home')
  AND "localOnly" = FALSE
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: FederationNotesOfUserSince :many
SELECT * FROM note
WHERE "userId" = sqlc.arg('user_id')
  AND visibility IN ('public', 'home')
  AND "localOnly" = FALSE
  AND id > sqlc.arg('since_id')::text
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: FederationCountLocalUsers :one
SELECT count(*) FROM "user" WHERE host IS NULL AND "isSuspended" = FALSE;

-- name: FederationCountLocalPublicNotes :one
SELECT count(*) FROM note WHERE "userHost" IS NULL AND visibility = 'public';

-- name: FederationProxyAccountName :one
SELECT u.username
FROM system_account sa
JOIN "user" u ON u.id = sa."userId"
WHERE sa.type = 'proxy'
LIMIT 1;

-- name: FederationDriveFileURLSet :exec
UPDATE drive_file SET url = sqlc.arg('url'), uri = sqlc.arg('uri') WHERE id = sqlc.arg('id');

-- name: FederationDriveFileOfURIAndUser :one
SELECT * FROM drive_file
WHERE uri = sqlc.arg('uri') AND "userId" IS NOT DISTINCT FROM sqlc.narg('user_id')::text
LIMIT 1;

-- name: FederationDriveFileLinkCreate :exec
INSERT INTO drive_file (
  id, "userId", "userHost", md5, name, type, size, comment, properties,
  "storedInternal", url, "accessKey", "thumbnailAccessKey",
  "webpublicAccessKey", "isSensitive", "isLink", uri, src
) VALUES (
  sqlc.arg('id'), sqlc.narg('user_id')::text, sqlc.narg('user_host')::text,
  sqlc.arg('md5'), sqlc.arg('name'), sqlc.arg('type'), sqlc.arg('size'),
  sqlc.narg('comment')::text, '{}'::jsonb, FALSE, sqlc.arg('url'),
  sqlc.narg('access_key')::text, sqlc.narg('thumbnail_access_key')::text,
  sqlc.narg('webpublic_access_key')::text, sqlc.arg('is_sensitive')::boolean,
  sqlc.arg('is_link')::boolean, sqlc.narg('uri')::text, sqlc.narg('src')::text
);

-- name: FederationRemoteUserOfURI :one
SELECT * FROM "user" WHERE uri = sqlc.arg('uri') AND host IS NOT NULL;

-- name: FederationNoteOfURIRemote :one
SELECT * FROM note WHERE uri = sqlc.arg('uri') AND "userHost" IS NOT NULL;

-- name: FederationFollowersOfHost :many
SELECT * FROM following
WHERE "followeeHost" = sqlc.arg('host')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: FederationFollowingOfHost :many
SELECT * FROM following
WHERE "followerHost" = sqlc.arg('host')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: FederationUsersOfHost :many
SELECT * FROM "user"
WHERE host = sqlc.arg('host')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: FederationCountRelations :one
SELECT
  COUNT(*) FILTER (WHERE "followeeHost" IS NOT NULL) AS subscribers,
  COUNT(*) FILTER (WHERE "followerHost" IS NOT NULL) AS publishers
FROM following;

-- name: FederationRemoteEmojis :many
SELECT * FROM emoji
WHERE host IS NOT NULL
  AND (sqlc.narg('host')::text IS NULL OR host = sqlc.narg('host')::text)
  AND (sqlc.narg('pattern')::text IS NULL OR name LIKE sqlc.narg('pattern')::text)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');
