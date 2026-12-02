-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The roles of the instance and the accounts that hold them.
--
-- The upstream implementation lives in the RoleService
-- (packages/backend/src/core/RoleService.ts). A role grants privileges to
-- the accounts it is assigned to, and the administration may change every
-- property of a role by naming it in a change and leaving the others alone.

-- name: RoleAll :many
SELECT * FROM role
ORDER BY "lastUsedAt" DESC, id DESC;

-- name: RoleOfID :one
SELECT * FROM role WHERE id = sqlc.arg('id');

-- name: RolePublicList :many
SELECT * FROM role
WHERE "isPublic" = TRUE AND "isExplorable" = TRUE
ORDER BY id;

-- name: RolePublicOfID :one
SELECT * FROM role
WHERE id = sqlc.arg('id') AND "isPublic" = TRUE;

-- name: RoleCreate :exec
INSERT INTO role (id, "updatedAt", name, description, "isPublic", "isModerator",
  "isAdministrator", policies, color, "canEditMembersByModerator", "lastUsedAt",
  target, "condFormula", "iconUrl", "asBadge", "displayOrder", "isExplorable",
  "preserveAssignmentOnMoveAccount")
VALUES (
  sqlc.arg('id'), sqlc.arg('updated_at'), sqlc.arg('name'), sqlc.arg('description'),
  sqlc.arg('is_public'), sqlc.arg('is_moderator'), sqlc.arg('is_administrator'),
  sqlc.arg('policies')::jsonb, sqlc.arg('color'), sqlc.arg('can_edit_members_by_moderator'),
  sqlc.arg('last_used_at'), sqlc.arg('target')::public.role_target_enum,
  sqlc.arg('cond_formula')::jsonb, sqlc.arg('icon_url'), sqlc.arg('as_badge'),
  sqlc.arg('display_order'), sqlc.arg('is_explorable'),
  sqlc.arg('preserve_assignment_on_move_account'));

-- name: RoleUpdate :exec
--
-- Only the properties that the caller named change. The flag of a column
-- tells that the caller named it: a column that is named is written as the
-- caller named it, and a column that is not named stays as the row holds it.
-- A nullable column that the caller names as null is cleared, which is why
-- the value of a column is read as a null rather than as a value.
UPDATE role SET
  name = CASE WHEN sqlc.arg('given_name')::boolean THEN sqlc.narg('name')::text ELSE name END,
  description = CASE WHEN sqlc.arg('given_description')::boolean THEN sqlc.narg('description')::text ELSE description END,
  "isPublic" = CASE WHEN sqlc.arg('given_is_public')::boolean THEN sqlc.narg('is_public')::boolean ELSE "isPublic" END,
  "isModerator" = CASE WHEN sqlc.arg('given_is_moderator')::boolean THEN sqlc.narg('is_moderator')::boolean ELSE "isModerator" END,
  "isAdministrator" = CASE WHEN sqlc.arg('given_is_administrator')::boolean THEN sqlc.narg('is_administrator')::boolean ELSE "isAdministrator" END,
  policies = CASE WHEN sqlc.arg('given_policies')::boolean THEN sqlc.narg('policies')::jsonb ELSE policies END,
  color = CASE WHEN sqlc.arg('given_color')::boolean THEN sqlc.narg('color')::text ELSE color END,
  "canEditMembersByModerator" = CASE WHEN sqlc.arg('given_can_edit_members_by_moderator')::boolean THEN sqlc.narg('can_edit_members_by_moderator')::boolean ELSE "canEditMembersByModerator" END,
  target = CASE WHEN sqlc.arg('given_target')::boolean THEN sqlc.narg('target')::public.role_target_enum ELSE target END,
  "condFormula" = CASE WHEN sqlc.arg('given_cond_formula')::boolean THEN sqlc.narg('cond_formula')::jsonb ELSE "condFormula" END,
  "iconUrl" = CASE WHEN sqlc.arg('given_icon_url')::boolean THEN sqlc.narg('icon_url')::text ELSE "iconUrl" END,
  "asBadge" = CASE WHEN sqlc.arg('given_as_badge')::boolean THEN sqlc.narg('as_badge')::boolean ELSE "asBadge" END,
  "displayOrder" = CASE WHEN sqlc.arg('given_display_order')::boolean THEN sqlc.narg('display_order')::integer ELSE "displayOrder" END,
  "isExplorable" = CASE WHEN sqlc.arg('given_is_explorable')::boolean THEN sqlc.narg('is_explorable')::boolean ELSE "isExplorable" END,
  "preserveAssignmentOnMoveAccount" = CASE WHEN sqlc.arg('given_preserve_assignment_on_move_account')::boolean THEN sqlc.narg('preserve_assignment_on_move_account')::boolean ELSE "preserveAssignmentOnMoveAccount" END,
  "updatedAt" = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id');

-- name: RoleDelete :exec
DELETE FROM role WHERE id = sqlc.arg('id');

-- name: RoleTouch :exec
UPDATE role SET "lastUsedAt" = sqlc.arg('last_used_at') WHERE id = sqlc.arg('id');

-- name: RoleAssignmentOf :one
SELECT * FROM role_assignment
WHERE "roleId" = sqlc.arg('role_id') AND "userId" = sqlc.arg('user_id');

-- name: RoleAssignmentCreate :exec
INSERT INTO role_assignment (id, "expiresAt", "roleId", "userId")
VALUES (sqlc.arg('id'), sqlc.arg('expires_at'), sqlc.arg('role_id'), sqlc.arg('user_id'));

-- name: RoleAssignmentDelete :exec
DELETE FROM role_assignment WHERE id = sqlc.arg('id');

-- name: RoleAssignmentsDesc :many
--
-- The assignments that ended stay out of the list, and the caller may page
-- from either end of it.
SELECT * FROM role_assignment
WHERE "roleId" = sqlc.arg('role_id')
  AND ("expiresAt" IS NULL OR "expiresAt" > sqlc.arg('now'))
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: RoleAssignmentsAsc :many
SELECT * FROM role_assignment
WHERE "roleId" = sqlc.arg('role_id')
  AND ("expiresAt" IS NULL OR "expiresAt" > sqlc.arg('now'))
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: RoleUsersCount :one
SELECT COUNT(*) FROM role_assignment
WHERE "roleId" = sqlc.arg('role_id')
  AND ("expiresAt" IS NULL OR "expiresAt" > sqlc.arg('now'));

-- name: RoleMutedChannelIDs :many
SELECT "channelId" FROM channel_muting
WHERE "userId" = sqlc.arg('user_id')
  AND ("expiresAt" IS NULL OR "expiresAt" > sqlc.arg('now'));
