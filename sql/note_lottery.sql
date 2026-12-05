-- name: NoteLotteryCreate :one
INSERT INTO note_lottery (id, note_id, source_note_id, owner_id, winner_count, ends_at, beacon_round, seed, seed_commit)
SELECT sqlc.arg(id), n.id, n.id, n."userId", sqlc.arg(winner_count), sqlc.arg(ends_at), sqlc.arg(beacon_round), sqlc.arg(seed), sqlc.arg(seed_commit)
FROM note AS n
WHERE n.id = sqlc.arg(note_id)
  AND n."userId" = sqlc.arg(owner_id)
FOR KEY SHARE
RETURNING *;

-- name: NoteLotteryForUpdate :one
SELECT * FROM note_lottery WHERE id = $1 FOR UPDATE;

-- name: NoteLotteryRead :one
SELECT * FROM note_lottery WHERE id = $1;

-- name: NoteLotteryByNoteID :one
SELECT * FROM note_lottery WHERE note_id = $1;

-- name: NoteLotteryForUpdateByNoteID :one
SELECT * FROM note_lottery WHERE note_id = $1 FOR UPDATE;

-- name: NoteLotteryByNoteIDs :many
SELECT * FROM note_lottery WHERE note_id = ANY($1::character varying[]);

-- name: NoteLotteryOwnerLock :one
SELECT id FROM "user" WHERE id = $1 FOR UPDATE;

-- name: NoteLotteryOwnerActiveCount :one
SELECT count(*)::bigint FROM note_lottery
WHERE owner_id = sqlc.arg(owner_id)::character varying(32) AND state IN ('open', 'frozen');

-- name: NoteLotteryClock :one
SELECT clock_timestamp()::timestamptz;

-- name: NoteLotteryInstanceEnabledForShare :one
SELECT COALESCE((
    SELECT policies->'enableNoteLottery' <> 'false'::jsonb
    FROM meta
    ORDER BY id DESC
    LIMIT 1
    FOR SHARE
), true)::boolean;

-- name: NoteLotteryDue :many
SELECT * FROM note_lottery
WHERE ((state = 'open' AND ends_at <= $1) OR state = 'frozen')
  AND seed IS NOT NULL
  AND beacon_round IS NOT NULL
ORDER BY ends_at, id
LIMIT 100;

-- name: NoteLotteryParticipantCount :one
SELECT count(*)::bigint FROM note_lottery_participant
WHERE lottery_id = $1 AND state = 'joined';

-- name: NoteLotteryAdminList :many
SELECT lottery.*,
       (SELECT count(*)::bigint
        FROM note_lottery_participant AS participant
        WHERE participant.lottery_id = lottery.id AND participant.state = 'joined') AS participant_count
FROM note_lottery AS lottery
WHERE (sqlc.narg(state)::text IS NULL OR lottery.state = sqlc.narg(state)::text)
  AND (sqlc.narg(before_id)::character varying(32) IS NULL OR lottery.id < sqlc.narg(before_id)::character varying(32))
ORDER BY lottery.created_at DESC, lottery.id DESC
LIMIT sqlc.arg(page_size)::integer;

-- name: NoteLotteryJoinedParticipantIDs :many
SELECT user_id FROM note_lottery_participant
WHERE lottery_id = $1 AND state = 'joined'
ORDER BY user_id COLLATE "C";

-- name: NoteLotteryParticipantCountsByLotteryIDs :many
SELECT lottery_id, count(*)::bigint AS participant_count
FROM note_lottery_participant
WHERE lottery_id = ANY($1::character varying[]) AND state = 'joined'
GROUP BY lottery_id;

-- name: NoteLotteryMyParticipationStatesByLotteryIDs :many
SELECT lottery_id, state
FROM note_lottery_participant
WHERE lottery_id = ANY($1::character varying[]) AND user_id = $2;

-- name: NoteLotteryAuditInsert :exec
INSERT INTO note_lottery_audit (id, lottery_id, actor_id, action, payload)
VALUES ($1, $2, $3, $4, $5);

-- name: NoteLotteryParticipantJoin :one
INSERT INTO note_lottery_participant (lottery_id, user_id, state, joined_at, withdrawn_at, credential)
VALUES ($1, $2, 'joined', $3, NULL, $4)
ON CONFLICT (lottery_id, user_id) DO UPDATE
SET state = 'joined', joined_at = EXCLUDED.joined_at, withdrawn_at = NULL, credential = EXCLUDED.credential
WHERE note_lottery_participant.state = 'withdrawn'
RETURNING *;

-- name: NoteLotteryParticipantLeave :one
UPDATE note_lottery_participant
SET state = 'withdrawn', withdrawn_at = $3
WHERE lottery_id = $1 AND user_id = $2 AND state = 'joined'
RETURNING *;

-- name: NoteLotteryParticipantRead :one
SELECT * FROM note_lottery_participant WHERE lottery_id = $1 AND user_id = $2;

-- name: NoteLotteryParticipantCredentialSet :one
UPDATE note_lottery_participant SET credential = $3
WHERE lottery_id = $1 AND user_id = $2 AND state = 'joined' AND credential = ''
RETURNING *;

-- name: NoteLotterySnapshotInsert :exec
INSERT INTO note_lottery_snapshot_entry (lottery_id, user_id, position)
SELECT $1::character varying(32), participant.user_id,
       row_number() OVER (ORDER BY participant.user_id COLLATE "C")::integer
FROM note_lottery_participant AS participant
WHERE participant.lottery_id = $1 AND participant.state = 'joined';

-- name: NoteLotterySnapshotRead :many
SELECT * FROM note_lottery_snapshot_entry
WHERE lottery_id = $1 ORDER BY position;

-- name: NoteLotteryFreeze :execrows
UPDATE note_lottery SET state = 'frozen', frozen_at = $2, participants_hash = $3
WHERE id = $1 AND state = 'open';

-- name: NoteLotteryCancel :execrows
UPDATE note_lottery SET state = 'cancelled', cancelled_at = $2
WHERE id = $1 AND state = 'open';

-- name: NoteLotteryWinnerInsert :exec
INSERT INTO note_lottery_winner (lottery_id, user_id, position)
VALUES ($1, $2, $3);

-- name: NoteLotteryDraw :execrows
UPDATE note_lottery SET state = 'drawn', drawn_at = $2, proof = $3
WHERE id = $1 AND state = 'frozen';

-- name: NoteLotteryWinnersRead :many
SELECT * FROM note_lottery_winner WHERE lottery_id = $1 ORDER BY position;

-- name: NoteLotteryNotificationOutboxInsert :exec
INSERT INTO note_lottery_notification_outbox (
    id, lottery_id, recipient_id, event_type, notification_id, available_at, created_at
) VALUES ($1, $2, $3, $4, $5, $6, $6)
ON CONFLICT (lottery_id, recipient_id, event_type) DO NOTHING;

-- name: NoteLotteryNotificationOutboxClaim :many
WITH next AS (
    SELECT id FROM note_lottery_notification_outbox
    WHERE delivered_at IS NULL
      AND available_at <= sqlc.arg(now)::timestamptz
      AND (claimed_until IS NULL OR claimed_until <= sqlc.arg(now)::timestamptz)
    ORDER BY available_at, created_at, id
    FOR UPDATE SKIP LOCKED
    LIMIT sqlc.arg(batch_size)
)
UPDATE note_lottery_notification_outbox AS outbox
SET attempts = outbox.attempts + 1,
    claimed_until = sqlc.arg(claimed_until)::timestamptz
FROM next
WHERE outbox.id = next.id
RETURNING outbox.id, outbox.lottery_id, outbox.recipient_id,
          outbox.event_type, outbox.notification_id, outbox.attempts;

-- name: NoteLotteryNotificationOutboxDelivered :execrows
UPDATE note_lottery_notification_outbox
SET delivered_at = $2, claimed_until = NULL, last_error = NULL
WHERE id = $1 AND delivered_at IS NULL;

-- name: NoteLotteryNotificationOutboxRetry :execrows
UPDATE note_lottery_notification_outbox
SET available_at = $2, claimed_until = NULL, last_error = $3
WHERE id = $1 AND delivered_at IS NULL;

-- name: NoteLotteryAuditRead :many
SELECT * FROM note_lottery_audit WHERE lottery_id = $1 ORDER BY id;
