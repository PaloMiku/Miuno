-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The games of reversi and the rules a game is played with.
--
-- The upstream implementation lives in
-- packages/backend/src/core/ReversiService.ts and in the endpoints
-- packages/backend/src/server/api/endpoints/reversi. A game is written once,
-- and the rules and the moves are written while it is not started or running.

-- name: ReversiGameCreate :exec
INSERT INTO reversi_game (id, "user1Id", "user2Id", map, "noIrregularRules", bw)
VALUES (sqlc.arg('id'), sqlc.arg('user1_id'), sqlc.arg('user2_id'),
  sqlc.arg('map'), sqlc.arg('no_irregular_rules'), 'random');

-- name: ReversiGameDelete :exec
DELETE FROM reversi_game WHERE id = sqlc.arg('id');

-- name: ReversiGameOfID :one
SELECT * FROM reversi_game WHERE id = sqlc.arg('id');

-- name: ReversiGames :many
SELECT * FROM reversi_game
WHERE (NOT sqlc.arg('mine')::boolean
    OR "user1Id" = sqlc.narg('user_id')::text
    OR "user2Id" = sqlc.narg('user_id')::text)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: ReversiGameBetweenUnstarted :one
SELECT * FROM reversi_game
WHERE (("user1Id" = sqlc.arg('user1_id') AND "user2Id" = sqlc.arg('user2_id'))
    OR ("user1Id" = sqlc.arg('user2_id') AND "user2Id" = sqlc.arg('user1_id')))
  AND "isStarted" = false
  AND id > sqlc.arg('since_id')
ORDER BY id DESC
LIMIT 1;

-- name: ReversiGameOfMineUnstarted :one
SELECT * FROM reversi_game
WHERE ("user1Id" = sqlc.arg('user_id') OR "user2Id" = sqlc.arg('user_id'))
  AND "isStarted" = false
  AND id > sqlc.arg('since_id')
ORDER BY id DESC
LIMIT 1;

-- name: ReversiGameSetReady :exec
UPDATE reversi_game SET
  "user1Ready" = CASE WHEN "user1Id" = sqlc.arg('user_id')
    THEN sqlc.arg('ready') ELSE "user1Ready" END,
  "user2Ready" = CASE WHEN "user2Id" = sqlc.arg('user_id')
    THEN sqlc.arg('ready') ELSE "user2Ready" END
WHERE id = sqlc.arg('id');

-- name: ReversiGameSetMap :exec
UPDATE reversi_game SET map = sqlc.arg('map') WHERE id = sqlc.arg('id');

-- name: ReversiGameSetBW :exec
UPDATE reversi_game SET bw = sqlc.arg('bw') WHERE id = sqlc.arg('id');

-- name: ReversiGameSetIsLlotheo :exec
UPDATE reversi_game SET "isLlotheo" = sqlc.arg('value') WHERE id = sqlc.arg('id');

-- name: ReversiGameSetCanPutEverywhere :exec
UPDATE reversi_game SET "canPutEverywhere" = sqlc.arg('value') WHERE id = sqlc.arg('id');

-- name: ReversiGameSetLoopedBoard :exec
UPDATE reversi_game SET "loopedBoard" = sqlc.arg('value') WHERE id = sqlc.arg('id');

-- name: ReversiGameSetTimeLimit :exec
UPDATE reversi_game SET "timeLimitForEachTurn" = sqlc.arg('value') WHERE id = sqlc.arg('id');

-- name: ReversiGameSetLogs :exec
UPDATE reversi_game SET logs = sqlc.arg('logs'), crc32 = sqlc.arg('crc32')::text
WHERE id = sqlc.arg('id');

-- name: ReversiGameStart :exec
UPDATE reversi_game SET
  "startedAt" = sqlc.arg('moment'),
  black = sqlc.arg('black')::integer,
  crc32 = sqlc.arg('crc32')::text,
  "isStarted" = true
WHERE id = sqlc.arg('id');

-- name: ReversiGameEnd :exec
UPDATE reversi_game SET
  "endedAt" = sqlc.arg('moment'),
  "winnerId" = sqlc.narg('winner_id'),
  "surrenderedUserId" = sqlc.narg('surrendered_user_id'),
  "timeoutUserId" = sqlc.narg('timeout_user_id'),
  "isEnded" = true
WHERE id = sqlc.arg('id');
