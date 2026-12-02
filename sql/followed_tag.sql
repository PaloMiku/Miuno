-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

-- name: FollowTag :exec
INSERT INTO followed_tag ("userId", name) VALUES (sqlc.arg('user_id'), sqlc.arg('name')) ON CONFLICT DO NOTHING;

-- name: UnfollowTag :exec
DELETE FROM followed_tag WHERE "userId" = sqlc.arg('user_id') AND name = sqlc.arg('name');

-- name: FollowedTags :many
SELECT name FROM followed_tag WHERE "userId" = sqlc.arg('user_id') ORDER BY name;
