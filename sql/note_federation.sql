-- SPDX-FileCopyrightText: misskey-go contributors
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
