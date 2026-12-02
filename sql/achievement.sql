-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The achievements of an account.
--
-- The upstream implementation lives in
-- packages/backend/src/core/AchievementService.ts. The list of the
-- achievements is a column of the profile of the account, and the port
-- reads it locked before it appends to it, so that two achievements that
-- arrive at once do not lose one of them.

-- name: AchievementProfileForUpdate :one
SELECT achievements FROM user_profile WHERE "userId" = sqlc.arg('user_id') FOR UPDATE;

-- name: AchievementProfileSet :exec
UPDATE user_profile SET achievements = sqlc.arg('achievements')::jsonb WHERE "userId" = sqlc.arg('user_id');
