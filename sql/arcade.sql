-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

-- name: ArcadeStart :one
INSERT INTO arcade_game ("userId", game, board) VALUES ($1, $2, $3)
ON CONFLICT ("userId", game) DO UPDATE SET board = excluded.board, revision = arcade_game.revision + 1
WHERE arcade_game.revision = sqlc.arg(expected)::integer
RETURNING revision, best;

-- name: ArcadeLoad :one
SELECT * FROM arcade_game WHERE "userId" = $1 AND game = $2;

-- name: ArcadeMove :one
UPDATE arcade_game SET board = $3, revision = revision + 1,
    best = CASE WHEN best = 0 THEN sqlc.arg(result)::integer WHEN sqlc.arg(result)::integer = 0 THEN best ELSE greatest(best, sqlc.arg(result)::integer) END
WHERE "userId" = $1 AND game = $2 AND revision = $4
RETURNING revision, best;

-- name: ArcadeRanking :many
SELECT a."userId", a.best, u.username FROM arcade_game a JOIN "user" u ON u.id = a."userId"
WHERE a.game = $1 AND a.best <> 0 AND NOT u."isSuspended" AND NOT u."isDeleted"
ORDER BY a.best DESC, a."userId" LIMIT 10;

-- name: ArcadeBest :one
UPDATE arcade_game SET
    best = CASE WHEN best = 0 THEN sqlc.arg(result)::integer ELSE greatest(best, sqlc.arg(result)::integer) END
WHERE "userId" = $1 AND game = $2
RETURNING best;

-- name: LanternRanking :many
SELECT a."userId", a.best, u.username FROM arcade_game a JOIN "user" u ON u.id = a."userId"
WHERE a.game = 'lantern2027' AND a.best > 1 AND NOT u."isSuspended" AND NOT u."isDeleted"
ORDER BY a.best DESC, a."userId" LIMIT 20;
