-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The durable deltas of the reactions of the notes and their write-back.
--
-- The upstream implementation lives in
-- packages/backend/src/core/ReactionsBufferingService.ts. The port keeps the
-- unapplied delta of every counter movement in PostgreSQL so that a committed
-- reaction can always be recovered, and writes the aggregated deltas into the
-- row of the note in a bounded transaction per note.

-- name: ReactionOutboxInsert :exec
INSERT INTO reaction_outbox (id, note_id, user_id, reaction, delta)
VALUES (sqlc.arg('id'), sqlc.arg('note_id'), sqlc.arg('user_id'), sqlc.arg('reaction'), sqlc.arg('delta'));

-- name: ReactionOutboxClaimNotes :many
WITH candidates(note_id, due_at) AS (
    SELECT o.note_id, MIN(o.available_at) AS due_at
    FROM reaction_outbox o
    WHERE o.applied_at IS NULL
      AND o.available_at <= sqlc.arg('now')::timestamptz
      AND (o.claimed_until IS NULL OR o.claimed_until <= sqlc.arg('now')::timestamptz)
    GROUP BY o.note_id
    ORDER BY MIN(o.available_at), o.note_id
    LIMIT sqlc.arg('limit')::int
),
claimed(note_id, attempts) AS (
    UPDATE reaction_outbox o
    SET claimed_until = sqlc.arg('claimed_until')::timestamptz,
        attempts = o.attempts + 1
    FROM candidates c
    WHERE o.note_id = c.note_id
      AND o.applied_at IS NULL
      AND o.available_at <= sqlc.arg('now')::timestamptz
      AND (o.claimed_until IS NULL OR o.claimed_until <= sqlc.arg('now')::timestamptz)
    RETURNING o.note_id, o.attempts
)
SELECT note_id, MAX(attempts)::int AS attempts
FROM claimed
GROUP BY note_id
ORDER BY note_id;

-- name: ReactionOutboxPendingForNote :many
SELECT id, note_id, user_id, reaction, delta
FROM reaction_outbox
WHERE note_id = sqlc.arg('note_id')::text
  AND applied_at IS NULL
ORDER BY id
FOR UPDATE;

-- name: ReactionOutboxMarkApplied :execrows
UPDATE reaction_outbox
SET applied_at = sqlc.arg('applied_at')::timestamptz,
    claimed_until = NULL,
    last_error = NULL
WHERE note_id = sqlc.arg('note_id')::text
  AND applied_at IS NULL
  AND id = ANY(sqlc.arg('ids')::text[]);

-- name: ReactionOutboxDefer :execrows
UPDATE reaction_outbox
SET available_at = sqlc.arg('available_at')::timestamptz,
    claimed_until = NULL,
    last_error = sqlc.arg('last_error')::text
WHERE note_id = sqlc.arg('note_id')::text
  AND applied_at IS NULL;

-- name: ReactionOutboxPurgeApplied :execrows
DELETE FROM reaction_outbox
WHERE applied_at IS NOT NULL
  AND applied_at < sqlc.arg('before')::timestamptz;

-- name: ReactionSnapshots :many
WITH pending AS (
    SELECT o.note_id, o.reaction, SUM(o.delta)::int AS delta
    FROM reaction_outbox o
    WHERE o.applied_at IS NULL
      AND o.note_id = ANY(sqlc.arg('note_ids')::text[])
    GROUP BY o.note_id, o.reaction
),
pending_by_note AS (
    SELECT note_id, jsonb_object_agg(reaction, delta) AS deltas
    FROM pending
    GROUP BY note_id
)
SELECT
    n.id AS note_id,
    COALESCE((
        SELECT jsonb_object_agg(
            e.key,
            to_jsonb(COALESCE((n.reactions->>e.key)::int, 0) + COALESCE((p.deltas->>e.key)::int, 0))
        )
        FROM jsonb_object_keys(COALESCE(n.reactions, '{}'::jsonb) || COALESCE(p.deltas, '{}'::jsonb)) AS e(key)
    ), '{}'::jsonb)::jsonb AS reactions,
    CASE
        WHEN p.note_id IS NULL THEN n."reactionAndUserPairCache"
        ELSE COALESCE((
            SELECT array_agg(cache.pair)
            FROM (
                SELECT r."userId" || '/' || r.reaction AS pair
                FROM note_reaction r
                WHERE r."noteId" = n.id
                ORDER BY
                    CASE WHEN array_position(COALESCE(n."reactionAndUserPairCache", ARRAY[]::text[]), r."userId" || '/' || r.reaction) IS NULL THEN 1 ELSE 0 END,
                    array_position(COALESCE(n."reactionAndUserPairCache", ARRAY[]::text[]), r."userId" || '/' || r.reaction),
                    r.id
                LIMIT sqlc.arg('pair_cache_max')::int
            ) cache
        ), ARRAY[]::text[])::text[]
    END AS pairs,
    (p.note_id IS NOT NULL)::boolean AS has_pending
FROM note n
LEFT JOIN pending_by_note p ON p.note_id = n.id
WHERE n.id = ANY(sqlc.arg('note_ids')::text[]);

-- name: NoteReactionLock :one
SELECT id, reactions, "reactionAndUserPairCache"
FROM note
WHERE id = sqlc.arg('id')::text
FOR UPDATE;

-- name: NoteReactionPairs :many
SELECT ("userId" || '/' || reaction)::text AS pair
FROM note_reaction
WHERE "noteId" = sqlc.arg('note_id')::text
ORDER BY id;

-- name: NoteReactionPairCacheUpdate :exec
UPDATE note
SET "reactionAndUserPairCache" = sqlc.arg('pairs')::text[]
WHERE id = sqlc.arg('id')::text;

-- name: NoteApplyReactionDeltas :execrows
UPDATE note SET
  reactions = reactions || (
    SELECT jsonb_object_agg(e.key, to_jsonb(COALESCE((reactions->>e.key)::int, 0) + (e.value)::int))
    FROM jsonb_each_text(sqlc.arg('deltas')::jsonb) AS e(key, value)
  ),
  "reactionAndUserPairCache" = sqlc.arg('pairs')::text[]
WHERE id = sqlc.arg('id')::text;

-- name: ReactionOutboxStatus :one
SELECT
    COUNT(*) FILTER (WHERE applied_at IS NULL)::bigint AS pending_count,
    COUNT(*) FILTER (WHERE applied_at IS NULL AND last_error IS NOT NULL)::bigint AS failed_count,
    (MIN(created_at) FILTER (WHERE applied_at IS NULL))::timestamptz AS oldest_pending_at,
    (MAX(applied_at) FILTER (WHERE applied_at IS NOT NULL))::timestamptz AS last_applied_at
FROM reaction_outbox;
