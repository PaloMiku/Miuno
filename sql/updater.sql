-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Durable summaries and append-only audit records of local upgrades.

-- name: UpdaterTaskCreate :exec
INSERT INTO updater_task (
    id, kind, state, "fromVersion", "toVersion", channel, "operatorId",
    "manifestSha256", "packageSha256", "backupPath", "errorCode",
    "createdAt", "updatedAt", "startedAt", "finishedAt"
) VALUES (
    sqlc.arg('id'), sqlc.arg('kind'), sqlc.arg('state'),
    sqlc.arg('from_version'), sqlc.arg('to_version'), sqlc.arg('channel'),
    sqlc.arg('operator_id'), sqlc.arg('manifest_sha256'), sqlc.arg('package_sha256'),
    sqlc.narg('backup_path'), sqlc.narg('error_code'), sqlc.arg('created_at'),
    sqlc.arg('updated_at'), sqlc.narg('started_at'), sqlc.narg('finished_at')
);

-- name: UpdaterTaskGet :one
SELECT * FROM updater_task WHERE id = $1;

-- name: UpdaterTaskGetForUpdate :one
SELECT * FROM updater_task WHERE id = $1 FOR UPDATE;

-- name: UpdaterTaskListRecent :many
SELECT * FROM updater_task
ORDER BY "createdAt" DESC, id DESC
LIMIT sqlc.arg('limit');

-- name: UpdaterTaskSync :exec
UPDATE updater_task
SET state = sqlc.arg('state'),
    "manifestSha256" = COALESCE(NULLIF(sqlc.arg('manifest_sha256')::text, ''), "manifestSha256"),
    "packageSha256" = COALESCE(NULLIF(sqlc.arg('package_sha256')::text, ''), "packageSha256"),
    "backupPath" = COALESCE(sqlc.narg('backup_path')::text, "backupPath"),
    "errorCode" = sqlc.narg('error_code')::text,
    "updatedAt" = sqlc.arg('updated_at'),
    "startedAt" = COALESCE("startedAt", CASE WHEN sqlc.arg('state')::text <> 'pending' THEN sqlc.arg('updated_at')::timestamptz ELSE NULL END),
    "finishedAt" = CASE WHEN sqlc.arg('state')::text IN ('succeeded', 'failed', 'rolled_back') THEN sqlc.arg('updated_at')::timestamptz ELSE NULL END
WHERE id = sqlc.arg('id');

-- name: UpdaterTaskAuditCreate :exec
INSERT INTO updater_task_audit (
    "taskId", "actorUserId", action, "fromState", "toState", "errorCode", detail
) VALUES (
    sqlc.arg('task_id'), sqlc.narg('actor_user_id'), sqlc.arg('action'),
    sqlc.arg('from_state'), sqlc.arg('to_state'), sqlc.narg('error_code'),
    sqlc.arg('detail')::jsonb
);

-- name: UpdaterTaskAuditListByTask :many
SELECT id, "taskId", "actorUserId", action, "fromState", "toState", "errorCode", detail, "createdAt"
FROM updater_task_audit
WHERE "taskId" = sqlc.arg('task_id')
ORDER BY "createdAt" ASC, id ASC;
