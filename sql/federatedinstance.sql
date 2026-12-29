-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The instances of the federation the instance knows, and the relay servers
-- the activities of the instance reach.
--
-- The upstream implementation lives in
-- packages/backend/src/core/FederatedInstanceService.ts and in
-- packages/backend/src/core/RelayService.ts. The host is compared in its
-- punycode form, and a new row holds the moment of the present in the column
-- firstRetrievedAt.

-- name: InstanceOfHost :one
SELECT * FROM instance WHERE host = sqlc.arg('host');

-- name: InstanceCreate :one
INSERT INTO instance (id, "firstRetrievedAt", host, "isBubbled")
VALUES (
  sqlc.arg('id'),
  sqlc.arg('first_retrieved_at'),
  sqlc.arg('host'),
  EXISTS (
    SELECT 1
    FROM (
      SELECT unnest(m."bubbleInstances") AS host
      FROM (SELECT "bubbleInstances" FROM meta ORDER BY id DESC LIMIT 1) AS m
    ) AS bubble
    WHERE lower(sqlc.arg('host')) = lower(bubble.host)
       OR right(lower(sqlc.arg('host')), length(bubble.host) + 1) = '.' || lower(bubble.host)
  )
)
ON CONFLICT (host) DO UPDATE SET host = EXCLUDED.host
RETURNING *;

-- name: InstanceAddUser :exec
-- Account creation and its instance count share the same transaction.
INSERT INTO instance (id, "firstRetrievedAt", host, "usersCount", "isBubbled")
VALUES (
  sqlc.arg('id'),
  sqlc.arg('first_retrieved_at'),
  sqlc.arg('host'),
  1,
  EXISTS (
    SELECT 1
    FROM (
      SELECT unnest(m."bubbleInstances") AS host
      FROM (SELECT "bubbleInstances" FROM meta ORDER BY id DESC LIMIT 1) AS m
    ) AS bubble
    WHERE lower(sqlc.arg('host')) = lower(bubble.host)
       OR right(lower(sqlc.arg('host')), length(bubble.host) + 1) = '.' || lower(bubble.host)
  )
)
ON CONFLICT (host) DO UPDATE SET "usersCount" = instance."usersCount" + 1;

-- name: InstanceAdjustFollowing :exec
UPDATE instance SET "followingCount" = GREATEST(0, "followingCount" + sqlc.arg('delta')::integer)
WHERE host = sqlc.arg('host');

-- name: InstanceAdjustFollowers :exec
UPDATE instance SET "followersCount" = GREATEST(0, "followersCount" + sqlc.arg('delta')::integer)
WHERE host = sqlc.arg('host');

-- name: InstanceAdjustNotes :exec
UPDATE instance SET "notesCount" = GREATEST(0, "notesCount" + sqlc.arg('delta')::integer)
WHERE host = sqlc.arg('host');

-- name: InstanceChartTrafficOfFederation :one
--
-- The five counters of the chart of the federation that the minor tick of
-- the upstream backend counts anew from the tables the chart follows
-- (packages/backend/src/core/chart/charts/federation.ts, tickMinor): the
-- instances of the federation the instance follows (sub), the ones that
-- follow it (pub), the ones it does both with (pubsub), and the ones of
-- them that are known and answering (subActive, pubActive). The hosts the
-- instance blocked are left out of every count, and the instances that
-- stopped answering are left out of the counts of the ones that answer.
SELECT
  (SELECT COUNT(DISTINCT "followeeHost") FROM following
    WHERE "followeeHost" IS NOT NULL
      AND "followeeHost" NOT ILIKE ALL(sqlc.arg('blocked')::text[])
      AND "followeeHost" NOT IN (SELECT host FROM instance WHERE "suspensionState" != 'none')) AS sub,
  (SELECT COUNT(DISTINCT "followerHost") FROM following
    WHERE "followerHost" IS NOT NULL
      AND "followerHost" NOT ILIKE ALL(sqlc.arg('blocked')::text[])
      AND "followerHost" NOT IN (SELECT host FROM instance WHERE "suspensionState" != 'none')) AS pub,
  (SELECT COUNT(DISTINCT f."followeeHost") FROM following f
    WHERE f."followeeHost" IS NOT NULL
      AND f."followeeHost" NOT ILIKE ALL(sqlc.arg('blocked')::text[])
      AND f."followeeHost" IN (SELECT "followerHost" FROM following WHERE "followerHost" IS NOT NULL)
      AND f."followeeHost" NOT IN (SELECT host FROM instance WHERE "suspensionState" != 'none')) AS pubsub,
  (SELECT COUNT(*) FROM instance
    WHERE host IN (SELECT "followeeHost" FROM following WHERE "followeeHost" IS NOT NULL)
      AND host NOT ILIKE ALL(sqlc.arg('blocked')::text[])
      AND "suspensionState" = 'none' AND "isNotResponding" = false) AS sub_active,
  (SELECT COUNT(*) FROM instance
    WHERE host IN (SELECT "followerHost" FROM following WHERE "followerHost" IS NOT NULL)
      AND host NOT ILIKE ALL(sqlc.arg('blocked')::text[])
      AND "suspensionState" = 'none' AND "isNotResponding" = false) AS pub_active;

-- name: InstanceUpdate :exec
--
-- The state of the instance of the federation is changed one column at a
-- time, and only the columns the caller names change.
--
-- Every column a change may write is named here, and the flag of the column
-- tells that the caller named it: a column that is named is written as the
-- caller named it, and a column that is not named stays as the row holds it.
UPDATE instance SET
  "firstRetrievedAt" = CASE WHEN sqlc.arg('given_first_retrieved_at')::boolean THEN sqlc.narg('first_retrieved_at')::timestamptz ELSE "firstRetrievedAt" END,
  "usersCount" = CASE WHEN sqlc.arg('given_users_count')::boolean THEN sqlc.narg('users_count')::integer ELSE "usersCount" END,
  "notesCount" = CASE WHEN sqlc.arg('given_notes_count')::boolean THEN sqlc.narg('notes_count')::integer ELSE "notesCount" END,
  "followingCount" = CASE WHEN sqlc.arg('given_following_count')::boolean THEN sqlc.narg('following_count')::integer ELSE "followingCount" END,
  "followersCount" = CASE WHEN sqlc.arg('given_followers_count')::boolean THEN sqlc.narg('followers_count')::integer ELSE "followersCount" END,
  "latestRequestReceivedAt" = CASE WHEN sqlc.arg('given_latest_request_received_at')::boolean THEN sqlc.narg('latest_request_received_at')::timestamptz ELSE "latestRequestReceivedAt" END,
  "isNotResponding" = CASE WHEN sqlc.arg('given_is_not_responding')::boolean THEN sqlc.narg('is_not_responding')::boolean ELSE "isNotResponding" END,
  "isBubbled" = CASE WHEN sqlc.arg('given_is_bubbled')::boolean THEN sqlc.narg('is_bubbled')::boolean ELSE "isBubbled" END,
  "softwareName" = CASE WHEN sqlc.arg('given_software_name')::boolean THEN sqlc.narg('software_name')::text ELSE "softwareName" END,
  "softwareVersion" = CASE WHEN sqlc.arg('given_software_version')::boolean THEN sqlc.narg('software_version')::text ELSE "softwareVersion" END,
  "openRegistrations" = CASE WHEN sqlc.arg('given_open_registrations')::boolean THEN sqlc.narg('open_registrations')::boolean ELSE "openRegistrations" END,
  name = CASE WHEN sqlc.arg('given_name')::boolean THEN sqlc.narg('name')::text ELSE name END,
  description = CASE WHEN sqlc.arg('given_description')::boolean THEN sqlc.narg('description')::text ELSE description END,
  "maintainerName" = CASE WHEN sqlc.arg('given_maintainer_name')::boolean THEN sqlc.narg('maintainer_name')::text ELSE "maintainerName" END,
  "maintainerEmail" = CASE WHEN sqlc.arg('given_maintainer_email')::boolean THEN sqlc.narg('maintainer_email')::text ELSE "maintainerEmail" END,
  "infoUpdatedAt" = CASE WHEN sqlc.arg('given_info_updated_at')::boolean THEN sqlc.narg('info_updated_at')::timestamptz ELSE "infoUpdatedAt" END,
  "suspensionState" = CASE WHEN sqlc.arg('given_suspension_state')::boolean THEN sqlc.narg('suspension_state')::public.instance_suspensionstate_enum ELSE "suspensionState" END,
  "iconUrl" = CASE WHEN sqlc.arg('given_icon_url')::boolean THEN sqlc.narg('icon_url')::text ELSE "iconUrl" END,
  "themeColor" = CASE WHEN sqlc.arg('given_theme_color')::boolean THEN sqlc.narg('theme_color')::text ELSE "themeColor" END,
  "faviconUrl" = CASE WHEN sqlc.arg('given_favicon_url')::boolean THEN sqlc.narg('favicon_url')::text ELSE "faviconUrl" END,
  "moderationNote" = CASE WHEN sqlc.arg('given_moderation_note')::boolean THEN sqlc.narg('moderation_note')::text ELSE "moderationNote" END,
  "notRespondingSince" = CASE WHEN sqlc.arg('given_not_responding_since')::boolean THEN sqlc.narg('not_responding_since')::timestamptz ELSE "notRespondingSince" END
WHERE id = sqlc.arg('id');

-- name: RelayList :many
SELECT * FROM relay ORDER BY id;

-- name: RelayCreate :one
INSERT INTO relay (id, inbox, status) VALUES (sqlc.arg('id'), sqlc.arg('inbox'), sqlc.arg('status'))
RETURNING *;

-- name: RelayAnswer :execrows
UPDATE relay SET status = sqlc.arg('status')
WHERE id = sqlc.arg('id') AND status = sqlc.arg('requesting') AND (inbox = sqlc.arg('inbox') OR inbox = NULLIF(sqlc.arg('shared_inbox'), ''));

-- name: RelayAcceptedInboxes :many
SELECT inbox FROM relay WHERE status = sqlc.arg('status') ORDER BY id;

-- name: RelayDelete :execrows
DELETE FROM relay WHERE inbox = sqlc.arg('inbox');

-- name: InstanceSetBubbled :exec
-- Sets the bubble state of every known instance against the suffix rules of a host list.
UPDATE instance SET "isBubbled" = EXISTS (
  SELECT 1 FROM unnest(sqlc.arg('hosts')::text[]) AS bubble(host)
  WHERE lower(instance.host) = lower(bubble.host)
     OR right(lower(instance.host), length(bubble.host) + 1) = '.' || lower(bubble.host)
);
