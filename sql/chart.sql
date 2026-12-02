-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

-- name: ChartNotesTotals :one
SELECT
  count(*) FILTER (WHERE "userHost" IS NULL) AS local_total,
  count(*) FILTER (WHERE "userHost" IS NOT NULL) AS remote_total
FROM note;

-- name: ChartUsersTotals :one
SELECT
  count(*) FILTER (WHERE host IS NULL) AS local_total,
  count(*) FILTER (WHERE host IS NOT NULL) AS remote_total
FROM "user";

-- name: ChartActiveUsersCleanHour :execrows
UPDATE __chart__active_users SET
  unique_temp___read = '{}', unique_temp___write = '{}',
  "unique_temp___registeredWithinWeek" = '{}', "unique_temp___registeredWithinMonth" = '{}',
  "unique_temp___registeredWithinYear" = '{}', "unique_temp___registeredOutsideWeek" = '{}',
  "unique_temp___registeredOutsideMonth" = '{}', "unique_temp___registeredOutsideYear" = '{}'
WHERE date > sqlc.arg('after_date')::int AND date < sqlc.arg('before_date')::int;

-- name: ChartActiveUsersCleanDay :execrows
UPDATE __chart_day__active_users SET
  unique_temp___read = '{}', unique_temp___write = '{}',
  "unique_temp___registeredWithinWeek" = '{}', "unique_temp___registeredWithinMonth" = '{}',
  "unique_temp___registeredWithinYear" = '{}', "unique_temp___registeredOutsideWeek" = '{}',
  "unique_temp___registeredOutsideMonth" = '{}', "unique_temp___registeredOutsideYear" = '{}'
WHERE date > sqlc.arg('after_date')::int AND date < sqlc.arg('before_date')::int;

-- name: ChartPerUserPvCleanHour :execrows
UPDATE __chart__per_user_pv SET unique_temp___upv_user = '{}', unique_temp___upv_visitor = '{}'
WHERE date > sqlc.arg('after_date')::int AND date < sqlc.arg('before_date')::int;

-- name: ChartPerUserPvCleanDay :execrows
UPDATE __chart_day__per_user_pv SET unique_temp___upv_user = '{}', unique_temp___upv_visitor = '{}'
WHERE date > sqlc.arg('after_date')::int AND date < sqlc.arg('before_date')::int;

-- name: ChartFederationCleanHour :execrows
UPDATE __chart__federation SET
  "unique_temp___deliveredInstances" = '{}', "unique_temp___inboxInstances" = '{}', unique_temp___stalled = '{}'
WHERE date > sqlc.arg('after_date')::int AND date < sqlc.arg('before_date')::int;

-- name: ChartFederationCleanDay :execrows
UPDATE __chart_day__federation SET
  "unique_temp___deliveredInstances" = '{}', "unique_temp___inboxInstances" = '{}', unique_temp___stalled = '{}'
WHERE date > sqlc.arg('after_date')::int AND date < sqlc.arg('before_date')::int;
