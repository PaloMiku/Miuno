-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The accounts of the instance, their profiles, their relations and the
-- queries of the administration of them.
--
-- The upstream implementation lives in
-- packages/backend/src/core/UserEntityService.ts, UserSearchService.ts,
-- AccountUpdateService.ts, SignupService.ts, UserSuspendService.ts and the
-- endpoints of the accounts they serve.

-- name: UserMovedTo :one
SELECT "movedToUri" FROM "user" WHERE id = sqlc.arg('id');

-- name: UserOfUsernameLowerLocal :one
SELECT * FROM "user"
WHERE "usernameLower" = lower(sqlc.arg('username')::text) AND host IS NULL;

-- name: UserOfUsernameLowerHost :one
SELECT * FROM "user"
WHERE "usernameLower" = lower(sqlc.arg('username')::text) AND host = sqlc.arg('host');

-- name: UsersOfIDs :many
SELECT * FROM "user" WHERE id = ANY(sqlc.arg('ids')::text[]);

-- name: UserProfileOfUser :one
SELECT * FROM user_profile WHERE "userId" = sqlc.arg('user_id');

-- name: UserProfilesOfIDs :many
--
-- The profiles of a page of accounts, read in one query: the detailed form of
-- an account holds its profile, and a list of accounts read them one by one.
SELECT * FROM user_profile WHERE "userId" = ANY(sqlc.arg('ids')::text[]);

-- name: UserLoginRecord :exec
--
-- A day the profile did not record is appended to the days it holds.
UPDATE user_profile SET "loggedInDates" = (
  SELECT CASE
    WHEN sqlc.arg('date')::text = ANY("loggedInDates") THEN "loggedInDates"
    ELSE "loggedInDates" || sqlc.arg('date')::text
  END)
WHERE "userId" = sqlc.arg('user_id');

-- name: UserRelationOfPair :one
--
-- The eight relations of one account to another, read together so that the
-- answer of a profile costs one round trip.
SELECT
  EXISTS (SELECT 1 FROM following WHERE "followerId" = sqlc.arg('me_id')::text AND "followeeId" = sqlc.arg('target_id')::text) AS is_following,
  EXISTS (SELECT 1 FROM following WHERE "followerId" = sqlc.arg('target_id')::text AND "followeeId" = sqlc.arg('me_id')::text) AS is_followed,
  EXISTS (SELECT 1 FROM follow_request WHERE "followerId" = sqlc.arg('me_id')::text AND "followeeId" = sqlc.arg('target_id')::text) AS has_pending_follow_request_from_you,
  EXISTS (SELECT 1 FROM follow_request WHERE "followerId" = sqlc.arg('target_id')::text AND "followeeId" = sqlc.arg('me_id')::text) AS has_pending_follow_request_to_you,
  EXISTS (SELECT 1 FROM blocking WHERE "blockerId" = sqlc.arg('me_id')::text AND "blockeeId" = sqlc.arg('target_id')::text) AS is_blocking,
  EXISTS (SELECT 1 FROM blocking WHERE "blockerId" = sqlc.arg('target_id')::text AND "blockeeId" = sqlc.arg('me_id')::text) AS is_blocked,
  EXISTS (SELECT 1 FROM muting WHERE "muterId" = sqlc.arg('me_id')::text AND "muteeId" = sqlc.arg('target_id')::text) AS is_muted,
  EXISTS (SELECT 1 FROM renote_muting WHERE "muterId" = sqlc.arg('me_id')::text AND "muteeId" = sqlc.arg('target_id')::text) AS is_renote_muted;

-- name: UserMemoOfPair :one
SELECT memo FROM user_memo
WHERE "userId" = sqlc.arg('me_id')::text AND "targetUserId" = sqlc.arg('target_id')::text;

-- name: UserRelationsOfTargets :many
--
-- The eight relations of the caller to a page of accounts, read in one query.
-- The left join of the following row carries the notify setting and the
-- replies the caller wants, which the per-pair read takes with a second query.
SELECT
  t.id::text AS target_id,
  EXISTS (SELECT 1 FROM following WHERE "followerId" = sqlc.arg('me_id')::text AND "followeeId" = t.id) AS is_following,
  EXISTS (SELECT 1 FROM following WHERE "followerId" = t.id AND "followeeId" = sqlc.arg('me_id')::text) AS is_followed,
  EXISTS (SELECT 1 FROM follow_request WHERE "followerId" = sqlc.arg('me_id')::text AND "followeeId" = t.id) AS has_pending_follow_request_from_you,
  EXISTS (SELECT 1 FROM follow_request WHERE "followerId" = t.id AND "followeeId" = sqlc.arg('me_id')::text) AS has_pending_follow_request_to_you,
  EXISTS (SELECT 1 FROM blocking WHERE "blockerId" = sqlc.arg('me_id')::text AND "blockeeId" = t.id) AS is_blocking,
  EXISTS (SELECT 1 FROM blocking WHERE "blockerId" = t.id AND "blockeeId" = sqlc.arg('me_id')::text) AS is_blocked,
  EXISTS (SELECT 1 FROM muting WHERE "muterId" = sqlc.arg('me_id')::text AND "muteeId" = t.id) AS is_muted,
  EXISTS (SELECT 1 FROM renote_muting WHERE "muterId" = sqlc.arg('me_id')::text AND "muteeId" = t.id) AS is_renote_muted,
  f.notify AS notify,
  f."withReplies" AS with_replies
FROM unnest(sqlc.arg('target_ids')::text[]) AS t(id)
LEFT JOIN following f
  ON f."followerId" = sqlc.arg('me_id')::text AND f."followeeId" = t.id;

-- name: UserMemosOfTargets :many
--
-- The memos the caller wrote about a page of accounts, read in one query.
SELECT "targetUserId", memo FROM user_memo
WHERE "userId" = sqlc.arg('me_id')::text AND "targetUserId" = ANY(sqlc.arg('target_ids')::text[]);

-- name: UserPinnedNoteIDs :many
SELECT "noteId" FROM user_note_pining WHERE "userId" = sqlc.arg('user_id') ORDER BY id DESC;

-- name: UserPinnedNoteIDsOfUsers :many
--
-- The pins of a page of accounts, read in one query. The rows are ordered by
-- their identifier, so that the pins of an account keep the order of the
-- newest first that UserPinnedNoteIDs gives them.
SELECT "userId", "noteId" FROM user_note_pining
WHERE "userId" = ANY(sqlc.arg('ids')::text[])
ORDER BY id DESC;

-- name: UserSecurityKeys :many
SELECT id, name, "lastUsed" FROM user_security_key WHERE "userId" = sqlc.arg('user_id');

-- name: UserSecurityKeyCount :one
SELECT count(*) FROM user_security_key WHERE "userId" = sqlc.arg('user_id');

-- name: UserPendingFollowRequestCount :one
SELECT count(*) FROM follow_request WHERE "followeeId" = sqlc.arg('user_id');

-- name: UsersNewestNotes :many
--
-- The newest note of every account named, in the order of the accounts.
SELECT DISTINCT ON ("userId") "userId", id
FROM note
WHERE "userId" = ANY(sqlc.arg('user_ids')::text[])
ORDER BY "userId", id DESC;

-- name: UserLastNoteID :one
SELECT id FROM note WHERE "userId" = sqlc.arg('user_id') ORDER BY id DESC LIMIT 1;

-- name: UserFolloweeIDs :many
SELECT "followeeId" FROM following WHERE "followerId" = sqlc.arg('me_id');

-- name: UserFollowingsOf :many
SELECT * FROM following WHERE "followerId" = sqlc.arg('me_id');

-- name: UserFollowRequestFolloweeIDs :many
SELECT "followeeId" FROM follow_request WHERE "followerId" = sqlc.arg('me_id');

-- name: UserBlockeeIDs :many
SELECT "blockeeId" FROM blocking WHERE "blockerId" = sqlc.arg('me_id');

-- name: UserBlockerIDs :many
SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('me_id');

-- name: UserMuteeIDs :many
SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.arg('me_id');

-- name: UserRenoteMuteeIDs :many
SELECT "muteeId" FROM renote_muting WHERE "muterId" = sqlc.arg('me_id');

-- name: UserPinCount :one
SELECT count(*) FROM user_note_pining WHERE "userId" = sqlc.arg('user_id');

-- name: UserPinExists :one
SELECT EXISTS (
  SELECT 1 FROM user_note_pining
  WHERE "userId" = sqlc.arg('user_id')::text AND "noteId" = sqlc.arg('note_id')::text);

-- name: UserPinCreate :exec
INSERT INTO user_note_pining (id, "userId", "noteId")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('note_id'));

-- name: UserPinDelete :exec
DELETE FROM user_note_pining
WHERE "userId" = sqlc.arg('user_id')::text AND "noteId" = sqlc.arg('note_id')::text;

-- name: UserPinsOfUserDelete :exec
DELETE FROM user_note_pining WHERE "userId" = sqlc.arg('user_id')::text;

-- name: UserPinnedNoteIDsOfIDs :many
SELECT "noteId" FROM user_note_pining
WHERE "userId" = sqlc.arg('user_id')::text AND "noteId" = ANY(sqlc.arg('note_ids')::text[]);

-- name: UserIPRecord :exec
INSERT INTO user_ip ("createdAt", "userId", ip)
VALUES (now(), sqlc.arg('user_id'), sqlc.arg('ip'))
ON CONFLICT ("userId", ip) DO NOTHING;

-- name: UserIPs :many
SELECT ip, "createdAt"
FROM user_ip
WHERE "userId" = sqlc.arg('user_id')
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: UserSigninHistory :many
SELECT id, ip, headers, success
FROM signin
WHERE "userId" = sqlc.arg('user_id')::text
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: UserSigninHistoryAsc :many
SELECT id, ip, headers, success
FROM signin
WHERE "userId" = sqlc.arg('user_id')::text
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: UserDirectory :many
--
-- The directory of the instance: the accounts that were active lately,
-- ordered by the number of the accounts that follow them.
SELECT u.* FROM "user" AS u
WHERE u."isSuspended" = FALSE
  AND (u."updatedAt" IS NULL OR u."updatedAt" > sqlc.arg('threshold')::timestamptz)
  AND (sqlc.narg('origin')::text IS NULL
    OR (sqlc.narg('origin')::text = 'local' AND u.host IS NULL)
    OR (sqlc.narg('origin')::text = 'remote' AND u.host IS NOT NULL))
  AND (sqlc.narg('me_id')::text IS NULL
    OR u.id NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.narg('me_id')::text))
ORDER BY (SELECT count(*) FROM following f WHERE f."followeeId" = u.id) DESC,
         u."username" ASC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: UserSearchByName :many
SELECT u.* FROM "user" AS u
WHERE (u."updatedAt" IS NULL OR u."updatedAt" > sqlc.arg('threshold')::timestamptz)
  AND u."isSuspended" = FALSE
  AND (u.name ILIKE sqlc.arg('name_pattern')::text
    OR (sqlc.narg('username_pattern')::text IS NOT NULL
      AND u."usernameLower" LIKE sqlc.narg('username_pattern')::text))
  AND (sqlc.narg('origin')::text IS NULL
    OR (sqlc.narg('origin')::text = 'local' AND u.host IS NULL)
    OR (sqlc.narg('origin')::text = 'remote' AND u.host IS NOT NULL))
  AND (sqlc.narg('me_id')::text IS NULL
    OR u.id NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.narg('me_id')::text))
ORDER BY u."updatedAt" DESC NULLS LAST
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: UserSearchByProfile :many
SELECT u.* FROM "user" AS u
WHERE u.id IN (
    SELECT prof."userId" FROM user_profile prof
    WHERE prof.description ILIKE sqlc.arg('profile_pattern')::text)
  AND (u."updatedAt" IS NULL OR u."updatedAt" > sqlc.arg('threshold')::timestamptz)
  AND u."isSuspended" = FALSE
  AND (sqlc.narg('origin')::text IS NULL
    OR (sqlc.narg('origin')::text = 'local' AND u.host IS NULL)
    OR (sqlc.narg('origin')::text = 'remote' AND u.host IS NOT NULL))
  AND (sqlc.narg('me_id')::text IS NULL
    OR u.id NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.narg('me_id')::text))
ORDER BY u."updatedAt" DESC NULLS LAST
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: UserSearchByUsernameAndHost :many
--
-- The accounts whose name and instance match, the accounts the caller
-- follows first, and the accounts that were updated lately before the
-- accounts that were not.
SELECT u.* FROM "user" AS u
WHERE u."isSuspended" = FALSE
  AND (sqlc.narg('username_pattern')::text IS NULL
    OR u."usernameLower" LIKE sqlc.narg('username_pattern')::text)
  AND (NOT sqlc.arg('local_host')::boolean OR u.host IS NULL)
  AND (sqlc.narg('host_pattern')::text IS NULL OR u.host LIKE sqlc.narg('host_pattern')::text)
ORDER BY
  CASE WHEN sqlc.narg('me_id')::text IS NOT NULL
        AND u.id IN (SELECT "followeeId" FROM following WHERE "followerId" = sqlc.narg('me_id')::text)
       THEN 0 ELSE 1 END,
  CASE WHEN u."updatedAt" IS NULL OR u."updatedAt" > sqlc.arg('threshold')::timestamptz THEN 0 ELSE 1 END,
  u."usernameLower" ASC
LIMIT sqlc.arg('limit');

-- name: RoleAllOrdered :many
SELECT r.* FROM role r ORDER BY r.id;

-- name: RoleAssignedOf :many
SELECT r.* FROM role r
JOIN role_assignment ra ON ra."roleId" = r.id
WHERE ra."userId" = sqlc.arg('user_id')
  AND (ra."expiresAt" IS NULL OR ra."expiresAt" > now());

-- name: RoleConditional :many
SELECT r.* FROM role r WHERE r.target = 'conditional';

-- name: RoleAssignedOfUsers :many
SELECT ra."userId", ra."roleId" FROM role_assignment ra
WHERE ra."userId" = ANY(sqlc.arg('user_ids')::text[])
  AND (ra."expiresAt" IS NULL OR ra."expiresAt" > now());

-- name: RoleOfIDs :many
SELECT r.* FROM role r WHERE r.id = ANY(sqlc.arg('ids')::text[]);

-- name: UserAdminList :many
SELECT u.* FROM "user" AS u
WHERE (sqlc.arg('state')::text = 'all'
    OR (sqlc.arg('state')::text = 'available' AND u."isSuspended" = FALSE)
    OR (sqlc.arg('state')::text = 'alive' AND u."updatedAt" > sqlc.arg('alive_since')::timestamptz)
    OR (sqlc.arg('state')::text = 'suspended' AND u."isSuspended" = TRUE)
    OR (sqlc.arg('state')::text IN ('admin', 'moderator', 'adminOrModerator')
      AND u.id = ANY(sqlc.arg('state_ids')::text[])))
  AND (sqlc.narg('origin')::text IS NULL
    OR (sqlc.narg('origin')::text = 'local' AND u.host IS NULL)
    OR (sqlc.narg('origin')::text = 'remote' AND u.host IS NOT NULL))
  AND (sqlc.narg('username_pattern')::text IS NULL
    OR u."usernameLower" LIKE sqlc.narg('username_pattern')::text)
  AND (sqlc.narg('host')::text IS NULL OR u.host = sqlc.narg('host')::text)
ORDER BY
  CASE WHEN sqlc.arg('sort')::text = '+follower' THEN u."followersCount" END DESC NULLS FIRST,
  CASE WHEN sqlc.arg('sort')::text = '-follower' THEN u."followersCount" END ASC NULLS LAST,
  CASE WHEN sqlc.arg('sort')::text = '+createdAt' THEN u.id END DESC NULLS FIRST,
  CASE WHEN sqlc.arg('sort')::text = '-createdAt' THEN u.id END ASC NULLS LAST,
  CASE WHEN sqlc.arg('sort')::text = '+updatedAt' THEN u."updatedAt" END DESC NULLS LAST,
  CASE WHEN sqlc.arg('sort')::text = '-updatedAt' THEN u."updatedAt" END ASC NULLS FIRST,
  CASE WHEN sqlc.arg('sort')::text = '+lastActiveDate' THEN u."lastActiveDate" END DESC NULLS LAST,
  CASE WHEN sqlc.arg('sort')::text = '-lastActiveDate' THEN u."lastActiveDate" END ASC NULLS FIRST,
  u.id ASC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: UserPrivilegedIDs :many
SELECT DISTINCT assign."userId"
FROM role_assignment assign
JOIN role ON role.id = assign."roleId"
WHERE role.target = 'manual'
  AND CASE sqlc.arg('state')::text
  WHEN 'moderator' THEN role."isModerator" = TRUE
  WHEN 'adminOrModerator' THEN role."isModerator" = TRUE OR role."isAdministrator" = TRUE
  ELSE role."isAdministrator" = TRUE
END;

-- name: UserOfEmail :one
SELECT u.* FROM "user" u
JOIN user_profile profile ON profile."userId" = u.id
WHERE profile.email = sqlc.arg('email')
LIMIT 1;

-- name: UserSuspend :exec
UPDATE "user" SET "isSuspended" = TRUE, "updatedAt" = now() WHERE id = sqlc.arg('id');

-- name: UserUnsuspend :exec
UPDATE "user" SET "isSuspended" = FALSE, "updatedAt" = now() WHERE id = sqlc.arg('id');

-- name: UserFollowRequestsDeleteOfUser :exec
DELETE FROM follow_request
WHERE "followeeId" = sqlc.arg('user_id')::text OR "followerId" = sqlc.arg('user_id')::text;

-- name: UserFollowingsDeleteOfFollower :exec
DELETE FROM following WHERE "followerId" = sqlc.arg('user_id');

-- name: UserModerationNoteSet :exec
UPDATE user_profile SET "moderationNote" = sqlc.arg('note') WHERE "userId" = sqlc.arg('user_id');

-- name: UserActiveAssignments :many
SELECT id, "roleId", "userId", "expiresAt"
FROM role_assignment
WHERE "userId" = sqlc.arg('user_id')
  AND ("expiresAt" IS NULL OR "expiresAt" > sqlc.arg('now')::timestamptz);

-- name: LocalUsernameTaken :one
SELECT EXISTS (SELECT 1 FROM "user" WHERE "usernameLower" = sqlc.arg('username_lower')::text AND host IS NULL);

-- name: SignupLockUsername :exec
SELECT pg_advisory_xact_lock(hashtext(sqlc.arg('key')::text));

-- name: SignupUserCreate :exec
INSERT INTO "user" (id, username, "usernameLower", token, "updatedAt")
VALUES (sqlc.arg('id'), sqlc.arg('username'), sqlc.arg('username_lower'), sqlc.arg('token'), now());

-- name: SignupKeypairCreate :exec
INSERT INTO user_keypair ("userId", "publicKey", "privateKey")
VALUES (sqlc.arg('user_id'), sqlc.arg('public_key'), sqlc.arg('private_key'));

-- name: SignupProfileCreate :exec
INSERT INTO user_profile ("userId", "autoAcceptFollowed", password)
VALUES (sqlc.arg('user_id'), TRUE, sqlc.arg('password'));

-- name: SignupUsedUsernameCreate :exec
INSERT INTO used_username (username, "createdAt") VALUES (sqlc.arg('username'), now());

-- name: UserRootSet :exec
UPDATE meta SET "rootUserId" = sqlc.arg('user_id')
WHERE id = (SELECT id FROM meta ORDER BY id DESC LIMIT 1)
  AND "rootUserId" IS NULL;

-- name: UsersWithoutKeypair :many
SELECT u.id FROM "user" u
WHERE u.host IS NULL
  AND NOT EXISTS (SELECT 1 FROM user_keypair k WHERE k."userId" = u.id);

-- name: UserKeypairCreateIfAbsent :exec
INSERT INTO user_keypair ("userId", "publicKey", "privateKey")
VALUES (sqlc.arg('user_id'), sqlc.arg('public_key'), sqlc.arg('private_key'))
ON CONFLICT ("userId") DO NOTHING;

-- name: UserPasswordSet :exec
UPDATE user_profile SET password = sqlc.arg('password') WHERE "userId" = sqlc.arg('user_id');

-- name: UserBackupSecretSet :exec
UPDATE user_profile SET "twoFactorBackupSecret" = sqlc.arg('secret')::varchar[]
WHERE "userId" = sqlc.arg('user_id');

-- name: SigninCreate :exec
INSERT INTO signin (id, "userId", ip, headers, success)
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('ip'), sqlc.arg('headers')::jsonb, sqlc.arg('success'));

-- name: UsernameUsed :one
SELECT EXISTS (SELECT 1 FROM used_username WHERE username = sqlc.arg('username')::text);

-- name: UserUpdate :exec
--
-- The account update: every column is written when the caller named it, and
-- left as it is when the caller did not.
UPDATE "user" SET
  "updatedAt" = sqlc.arg('updated_at')::timestamptz,
  name = CASE WHEN sqlc.arg('name_given')::boolean THEN sqlc.narg('name')::text ELSE name END,
  "isLocked" = CASE WHEN sqlc.arg('is_locked_given')::boolean THEN sqlc.arg('is_locked')::boolean ELSE "isLocked" END,
  "isExplorable" = CASE WHEN sqlc.arg('is_explorable_given')::boolean THEN sqlc.arg('is_explorable')::boolean ELSE "isExplorable" END,
  "hideOnlineStatus" = CASE WHEN sqlc.arg('hide_online_status_given')::boolean THEN sqlc.arg('hide_online_status')::boolean ELSE "hideOnlineStatus" END,
  "requireSigninToViewContents" = CASE WHEN sqlc.arg('require_signin_given')::boolean THEN sqlc.arg('require_signin')::boolean ELSE "requireSigninToViewContents" END,
  "isBot" = CASE WHEN sqlc.arg('is_bot_given')::boolean THEN sqlc.arg('is_bot')::boolean ELSE "isBot" END,
  "isCat" = CASE WHEN sqlc.arg('is_cat_given')::boolean THEN sqlc.arg('is_cat')::boolean ELSE "isCat" END,
  "makeNotesFollowersOnlyBefore" = CASE WHEN sqlc.arg('make_notes_followers_given')::boolean THEN sqlc.narg('make_notes_followers')::integer ELSE "makeNotesFollowersOnlyBefore" END,
  "makeNotesHiddenBefore" = CASE WHEN sqlc.arg('make_notes_hidden_given')::boolean THEN sqlc.narg('make_notes_hidden')::integer ELSE "makeNotesHiddenBefore" END,
  "avatarId" = CASE WHEN sqlc.arg('avatar_given')::boolean THEN sqlc.narg('avatar_id')::text ELSE "avatarId" END,
  "avatarUrl" = CASE WHEN sqlc.arg('avatar_given')::boolean THEN sqlc.narg('avatar_url')::text ELSE "avatarUrl" END,
  "avatarBlurhash" = CASE WHEN sqlc.arg('avatar_given')::boolean THEN sqlc.narg('avatar_blurhash')::text ELSE "avatarBlurhash" END,
  "bannerId" = CASE WHEN sqlc.arg('banner_given')::boolean THEN sqlc.narg('banner_id')::text ELSE "bannerId" END,
  "bannerUrl" = CASE WHEN sqlc.arg('banner_given')::boolean THEN sqlc.narg('banner_url')::text ELSE "bannerUrl" END,
  "bannerBlurhash" = CASE WHEN sqlc.arg('banner_given')::boolean THEN sqlc.narg('banner_blurhash')::text ELSE "bannerBlurhash" END,
  "avatarDecorations" = CASE WHEN sqlc.arg('avatar_decorations_given')::boolean THEN sqlc.arg('avatar_decorations')::jsonb ELSE "avatarDecorations" END,
  emojis = sqlc.arg('emojis')::varchar[],
  tags = sqlc.arg('tags')::varchar[],
  "alsoKnownAs" = CASE WHEN sqlc.arg('also_known_as_given')::boolean THEN sqlc.narg('also_known_as')::text ELSE "alsoKnownAs" END,
  "chatScope" = CASE WHEN sqlc.arg('chat_scope_given')::boolean THEN sqlc.arg('chat_scope')::text ELSE "chatScope" END
WHERE id = sqlc.arg('id');

-- name: UserProfileUpdate :exec
UPDATE user_profile SET
  description = CASE WHEN sqlc.arg('description_given')::boolean THEN sqlc.narg('description')::text ELSE description END,
  "followedMessage" = CASE WHEN sqlc.arg('followed_message_given')::boolean THEN sqlc.narg('followed_message')::text ELSE "followedMessage" END,
  location = CASE WHEN sqlc.arg('location_given')::boolean THEN sqlc.narg('location')::text ELSE location END,
  birthday = CASE WHEN sqlc.arg('birthday_given')::boolean THEN sqlc.narg('birthday')::text ELSE birthday END,
  lang = CASE WHEN sqlc.arg('lang_given')::boolean THEN sqlc.narg('lang')::text ELSE lang END,
  "followingVisibility" = CASE WHEN sqlc.arg('following_visibility_given')::boolean THEN sqlc.narg('following_visibility')::user_profile_followingvisibility_enum ELSE "followingVisibility" END,
  "followersVisibility" = CASE WHEN sqlc.arg('followers_visibility_given')::boolean THEN sqlc.narg('followers_visibility')::user_profile_followersvisibility_enum ELSE "followersVisibility" END,
  "publicReactions" = CASE WHEN sqlc.arg('public_reactions_given')::boolean THEN sqlc.arg('public_reactions')::boolean ELSE "publicReactions" END,
  "carefulBot" = CASE WHEN sqlc.arg('careful_bot_given')::boolean THEN sqlc.arg('careful_bot')::boolean ELSE "carefulBot" END,
  "autoAcceptFollowed" = CASE WHEN sqlc.arg('auto_accept_followed_given')::boolean THEN sqlc.arg('auto_accept_followed')::boolean ELSE "autoAcceptFollowed" END,
  "noCrawle" = CASE WHEN sqlc.arg('no_crawle_given')::boolean THEN sqlc.arg('no_crawle')::boolean ELSE "noCrawle" END,
  "preventAiLearning" = CASE WHEN sqlc.arg('prevent_ai_learning_given')::boolean THEN sqlc.arg('prevent_ai_learning')::boolean ELSE "preventAiLearning" END,
  "injectFeaturedNote" = CASE WHEN sqlc.arg('inject_featured_note_given')::boolean THEN sqlc.arg('inject_featured_note')::boolean ELSE "injectFeaturedNote" END,
  "receiveAnnouncementEmail" = CASE WHEN sqlc.arg('receive_announcement_email_given')::boolean THEN sqlc.arg('receive_announcement_email')::boolean ELSE "receiveAnnouncementEmail" END,
  "autoSensitive" = CASE WHEN sqlc.arg('auto_sensitive_given')::boolean THEN sqlc.arg('auto_sensitive')::boolean ELSE "autoSensitive" END,
  "followApprovalLocalSeconds" = CASE WHEN sqlc.arg('follow_approval_local_given')::boolean THEN sqlc.narg('follow_approval_local')::integer ELSE "followApprovalLocalSeconds" END,
  "followApprovalRemoteSeconds" = CASE WHEN sqlc.arg('follow_approval_remote_given')::boolean THEN sqlc.narg('follow_approval_remote')::integer ELSE "followApprovalRemoteSeconds" END,
  "pinnedPageId" = CASE WHEN sqlc.arg('pinned_page_id_given')::boolean THEN sqlc.narg('pinned_page_id')::text ELSE "pinnedPageId" END,
  "alwaysMarkNsfw" = CASE WHEN sqlc.arg('always_mark_nsfw_given')::boolean THEN sqlc.arg('always_mark_nsfw')::boolean ELSE "alwaysMarkNsfw" END,
  "enableWordMute" = CASE WHEN sqlc.arg('enable_word_mute_given')::boolean THEN sqlc.arg('enable_word_mute')::boolean ELSE "enableWordMute" END,
  "mutedWords" = CASE WHEN sqlc.arg('muted_words_given')::boolean THEN sqlc.arg('muted_words')::jsonb ELSE "mutedWords" END,
  "hardMutedWords" = CASE WHEN sqlc.arg('hard_muted_words_given')::boolean THEN sqlc.arg('hard_muted_words')::jsonb ELSE "hardMutedWords" END,
  "hardMutedEmojis" = CASE WHEN sqlc.arg('hard_muted_emojis_given')::boolean THEN sqlc.arg('hard_muted_emojis')::jsonb ELSE "hardMutedEmojis" END,
  "mutedInstances" = CASE WHEN sqlc.arg('muted_instances_given')::boolean THEN sqlc.arg('muted_instances')::jsonb ELSE "mutedInstances" END,
  "notificationRecieveConfig" = CASE WHEN sqlc.arg('notification_recieve_config_given')::boolean THEN sqlc.arg('notification_recieve_config')::jsonb ELSE "notificationRecieveConfig" END,
  "emailNotificationTypes" = CASE WHEN sqlc.arg('email_notification_types_given')::boolean THEN sqlc.arg('email_notification_types')::jsonb ELSE "emailNotificationTypes" END,
  fields = CASE WHEN sqlc.arg('fields_given')::boolean THEN sqlc.arg('fields')::jsonb ELSE fields END,
  "verifiedLinks" = sqlc.arg('verified_links')::varchar[]
WHERE "userId" = sqlc.arg('user_id');

-- name: UsersOfLocalUsernames :many
SELECT * FROM "user"
WHERE "usernameLower" = ANY(sqlc.arg('usernames')::text[]) AND host IS NULL;

-- name: UserAvatarClear :exec
UPDATE "user"
SET "avatarId" = NULL, "avatarUrl" = NULL, "avatarBlurhash" = NULL, "updatedAt" = now()
WHERE id = sqlc.arg('id');

-- name: UserBannerClear :exec
UPDATE "user"
SET "bannerId" = NULL, "bannerUrl" = NULL, "bannerBlurhash" = NULL, "updatedAt" = now()
WHERE id = sqlc.arg('id');

-- name: UserHideOnlineStatusSet :exec
UPDATE "user" SET "hideOnlineStatus" = sqlc.arg('hide')::boolean WHERE id = sqlc.arg('id');

-- name: UserMemoDelete :exec
DELETE FROM user_memo
WHERE "userId" = sqlc.arg('user_id') AND "targetUserId" = sqlc.arg('target_user_id');

-- name: UserMemoSet :exec
INSERT INTO user_memo (id, "userId", "targetUserId", memo)
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('target_user_id'), sqlc.arg('memo'))
ON CONFLICT ("userId", "targetUserId")
DO UPDATE SET memo = EXCLUDED.memo;

-- name: UserSecurityKeysDelete :exec
DELETE FROM user_security_key WHERE "userId" = sqlc.arg('user_id');

-- name: UserSecurityKeyDelete :exec
DELETE FROM user_security_key
WHERE "userId" = sqlc.arg('user_id') AND id = sqlc.arg('id');

-- name: UserSecurityKeyRename :exec
UPDATE user_security_key SET name = sqlc.arg('name') WHERE id = sqlc.arg('id');

-- name: UserMfaUnset :exec
UPDATE user_profile
SET "twoFactorSecret" = NULL, "twoFactorBackupSecret" = NULL,
    "twoFactorTempSecret" = NULL,
    "twoFactorEnabled" = FALSE, "usePasswordLessLogin" = FALSE
WHERE "userId" = sqlc.arg('user_id');

-- name: UserPasswordLessLoginOff :exec
UPDATE user_profile SET "usePasswordLessLogin" = FALSE
WHERE "userId" = sqlc.arg('user_id');

-- name: UserPasswordLessLoginSet :exec
UPDATE user_profile SET "usePasswordLessLogin" = sqlc.arg('value')::boolean
WHERE "userId" = sqlc.arg('user_id');

-- name: UserProfileTwoFactorTempSecretSet :exec
UPDATE user_profile SET "twoFactorTempSecret" = sqlc.arg('secret')::text
WHERE "userId" = sqlc.arg('user_id');

-- name: UserProfileTwoFactorEnable :execrows
UPDATE user_profile
SET "twoFactorSecret" = sqlc.arg('secret')::text,
    "twoFactorBackupSecret" = sqlc.arg('backup_secret')::varchar[],
    "twoFactorTempSecret" = NULL,
    "twoFactorEnabled" = TRUE
WHERE "userId" = sqlc.arg('user_id')
  AND "twoFactorTempSecret" = sqlc.arg('secret')::text;

-- name: UserTokenOf :one
SELECT token FROM "user" WHERE id = sqlc.arg('id');

-- name: UserFollowingsWithReplies :many
SELECT "followeeId", "withReplies" FROM following WHERE "followerId" = sqlc.arg('user_id');
