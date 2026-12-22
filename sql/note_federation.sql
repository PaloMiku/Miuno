-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

-- name: NoteFederationEventCreate :exec
INSERT INTO note_federation_event ("noteId", payload)
VALUES (sqlc.arg('note_id'), sqlc.arg('payload'));

-- name: NoteFederationEventClaim :many
--
-- The batch takes the oldest event of each note: a note that was written and
-- then edited or withdrawn is delivered in that order, so an event of a note
-- waits for the events of the same note that are older than it. The events of
-- two notes are told apart, so a batch may carry them together.
WITH next_events AS (
    SELECT e.id FROM note_federation_event e
    WHERE (e."leaseUntil" IS NULL OR e."leaseUntil" <= CURRENT_TIMESTAMP)
      AND NOT EXISTS (
          SELECT 1 FROM note_federation_event older
          WHERE older."noteId" = e."noteId" AND older.id < e.id
      )
    ORDER BY e.id
    LIMIT sqlc.arg('batch')
    FOR UPDATE SKIP LOCKED
)
UPDATE note_federation_event e
SET "leaseToken" = sqlc.arg('lease_token'), "leaseUntil" = CURRENT_TIMESTAMP + interval '1 minute'
FROM next_events
WHERE e.id = next_events.id
RETURNING e.id, e.payload;

-- name: NoteFederationEventAck :execrows
DELETE FROM note_federation_event
WHERE id = ANY(sqlc.arg('ids')::bigint[]) AND "leaseToken" = sqlc.arg('lease_token');

-- name: NoteFederationEventRelease :exec
UPDATE note_federation_event
SET "leaseToken" = NULL, "leaseUntil" = CURRENT_TIMESTAMP + interval '5 seconds'
WHERE id = ANY(sqlc.arg('ids')::bigint[]) AND "leaseToken" = sqlc.arg('lease_token');

-- name: NoteRemoteInteractors :many
--
-- The accounts of the other instances that replied to, renoted or reacted to
-- a note. The upstream backend sends the change of a note to them as well,
-- so that they hear that the note was edited.
SELECT DISTINCT uid FROM (
    SELECT n."userId"::text AS uid
    FROM note n
    WHERE n."replyId" = sqlc.arg('note_id')::text
      AND n."userId" <> sqlc.arg('user_id')::text
      AND n."userHost" IS NOT NULL
    UNION
    SELECT n."userId"::text AS uid
    FROM note n
    WHERE n."renoteId" = sqlc.arg('note_id')::text
      AND n."userId" <> sqlc.arg('user_id')::text
      AND n."userHost" IS NOT NULL
    UNION
    SELECT r."userId"::text AS uid
    FROM note_reaction r
    JOIN "user" u ON u.id = r."userId"
    WHERE r."noteId" = sqlc.arg('note_id')::text
      AND r."userId" <> sqlc.arg('user_id')::text
      AND u.host IS NOT NULL
) interactors;
