-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The rules that decide which notifications an account receives.
--
-- The upstream implementation lives in
-- packages/backend/src/core/NotificationService.ts. The account that muted
-- the sender receives nothing, and the account that is followed by the
-- sender or that is in the list of the sender receives the notification.

-- name: PollEndedRecipients :many
SELECT DISTINCT u.id FROM "user" u
WHERE u.host IS NULL AND u.id IN (
    SELECT "userId" FROM poll_vote WHERE "noteId" = sqlc.arg('note_id')
    UNION
    SELECT "userId" FROM note WHERE id = sqlc.arg('note_id')
);

-- name: MutingExists :one
SELECT EXISTS (SELECT 1 FROM muting WHERE "muterId" = sqlc.arg('muter_id') AND "muteeId" = sqlc.arg('mutee_id'));

-- name: NotificationMutedNotifiers :many
SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.arg('user_id');

-- name: FollowingExists :one
SELECT EXISTS (SELECT 1 FROM following WHERE "followerId" = sqlc.arg('follower_id') AND "followeeId" = sqlc.arg('followee_id'));

-- name: NotificationTimelineAppendTrim :one
WITH inserted AS (
    INSERT INTO notification_timeline ("id", "userId", "data")
    VALUES (sqlc.arg('id')::text, sqlc.arg('user_id')::text, sqlc.arg('data')::jsonb)
    ON CONFLICT ("id") DO NOTHING
    RETURNING "id"
  ),
  cutoff AS (
    SELECT t."id"
    FROM notification_timeline t
    WHERE t."userId" = sqlc.arg('user_id')::text
    ORDER BY t."id" DESC
    OFFSET sqlc.arg('limit')::integer - 1
    LIMIT 1
  ),
  trimmed AS (
    DELETE FROM notification_timeline nt
    WHERE EXISTS (SELECT 1 FROM inserted)
      AND nt."userId" = sqlc.arg('user_id')::text
      AND nt."id" <= (SELECT "id" FROM cutoff)
  )
SELECT EXISTS (SELECT 1 FROM inserted) AS written;

-- name: NotificationTimelinePageAsc :many
SELECT id, "userId", data FROM notification_timeline
WHERE "userId" = sqlc.arg('user_id') AND "id" > sqlc.arg('since_id')
ORDER BY "id" ASC
LIMIT sqlc.arg('limit');

-- name: NotificationTimelinePageBetween :many
SELECT id, "userId", data FROM notification_timeline
WHERE "userId" = sqlc.arg('user_id')
  AND "id" < sqlc.arg('until_id') AND "id" > sqlc.arg('since_id')
ORDER BY "id" DESC
LIMIT sqlc.arg('limit');

-- name: NotificationTimelinePageBefore :many
SELECT id, "userId", data FROM notification_timeline
WHERE "userId" = sqlc.arg('user_id') AND "id" < sqlc.arg('until_id')
ORDER BY "id" DESC
LIMIT sqlc.arg('limit');

-- name: NotificationTimelinePageNewest :many
SELECT id, "userId", data FROM notification_timeline
WHERE "userId" = sqlc.arg('user_id')
ORDER BY "id" DESC
LIMIT sqlc.arg('limit');

-- name: NotificationTimelineFlush :exec
DELETE FROM notification_timeline WHERE "userId" = sqlc.arg('user_id');

-- name: NotificationTimelineLatest :one
SELECT id, "userId", data FROM notification_timeline
WHERE "userId" = sqlc.arg('user_id')
ORDER BY "id" DESC
LIMIT 1;

-- name: NotificationTimelineCount :one
SELECT count(*) FROM notification_timeline WHERE "userId" = sqlc.arg('user_id');

-- name: NotificationTimelineCountSince :one
SELECT count(*) FROM notification_timeline
WHERE "userId" = sqlc.arg('user_id') AND "id" >= sqlc.arg('since_id');

-- name: NotificationReadStateSet :exec
INSERT INTO notification_read_state ("userId", "notificationId")
VALUES (sqlc.arg('user_id'), sqlc.arg('notification_id'))
ON CONFLICT ("userId") DO UPDATE SET "notificationId" = EXCLUDED."notificationId";

-- name: NotificationReadStateOf :one
SELECT "notificationId" FROM notification_read_state WHERE "userId" = sqlc.arg('user_id');

-- name: NotificationReadStateFlush :exec
DELETE FROM notification_read_state WHERE "userId" = sqlc.arg('user_id');
