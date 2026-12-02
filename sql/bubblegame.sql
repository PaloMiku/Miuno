-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The records of the bubble game and the weekly ranking they form.
--
-- The upstream implementation lives in
-- packages/backend/src/core/BubbleGameRecordService.ts and in the endpoints
-- packages/backend/src/server/api/endpoints/bubble-game. A record is written
-- once and the ranking reads the ten best scores of the last seven days.

-- name: BubbleGameRecordInsert :exec
INSERT INTO bubble_game_record (id, "userId", "seededAt", seed, "gameVersion",
  "gameMode", score, logs)
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('seeded_at'), sqlc.arg('seed'),
  sqlc.arg('game_version'), sqlc.arg('game_mode'), sqlc.arg('score'), sqlc.arg('logs'));

-- name: BubbleGameRanking :many
SELECT * FROM bubble_game_record
WHERE "gameMode" = sqlc.arg('game_mode')
  AND "seededAt" >= sqlc.arg('since')
ORDER BY score DESC, id ASC
LIMIT 10;
