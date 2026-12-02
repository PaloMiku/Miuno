-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The custom emojis of the instance.
--
-- The upstream implementation lives in the CustomEmojiService
-- (packages/backend/src/core/CustomEmojiService.ts). The emojis of the
-- instance have no host and the emojis of the other instances have one,
-- and the administration reads them through the filters of the v2 list.

-- name: EmojiOfID :one
SELECT * FROM emoji WHERE id = sqlc.arg('id');

-- name: EmojiOfName :one
SELECT * FROM emoji WHERE name = sqlc.arg('name') AND host IS NULL LIMIT 1;

-- name: EmojiOfLocalName :one
SELECT * FROM emoji WHERE name = sqlc.arg('name') AND host IS NULL LIMIT 1;

-- name: EmojiOfHostAndName :one
SELECT * FROM emoji WHERE name = sqlc.arg('name') AND host = sqlc.arg('host') LIMIT 1;

-- name: EmojiURLsOfHostAndNames :many
--
-- The addresses of the emojis of the hosts and the names that are named, read
-- in one query: a page of notes of other instances carries an emoji of every
-- instance of it, and the packing of the page reads them together rather than
-- one query for every name. The caller reads the pair it asked for out of the
-- rows, because the arrays may name a name of one host and a host of another.
SELECT name, host, "publicUrl", "originalUrl"
FROM emoji
WHERE name = ANY(sqlc.arg('names')::text[])
  AND host = ANY(sqlc.arg('hosts')::text[]);

-- name: EmojiURLsOfLocalNames :many
--
-- The addresses of the emojis of the instance that are named, read in one
-- query: a page of notes carries the emojis of the instance, and the page
-- reads them together rather than one query for every name.
SELECT name, "publicUrl", "originalUrl"
FROM emoji
WHERE name = ANY(sqlc.arg('names')::text[]) AND host IS NULL;

-- name: EmojiAll :many
SELECT * FROM emoji WHERE host IS NULL ORDER BY id ASC;

-- name: EmojiSimple :many
SELECT name, aliases, category, "publicUrl", "originalUrl", "localOnly",
       "isSensitive", "roleIdsThatCanBeUsedThisEmojiAsReaction"
FROM emoji
WHERE host IS NULL
ORDER BY category ASC, name ASC;

-- name: EmojiListDesc :many
--
-- The limit is a null when the caller names a text, because the upstream
-- backend reads every emoji of the instance and filters the text itself.
SELECT * FROM emoji
WHERE host IS NULL
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.narg('list_limit')::bigint;

-- name: EmojiListAsc :many
SELECT * FROM emoji
WHERE host IS NULL
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.narg('list_limit')::bigint;

-- name: EmojiCreate :exec
INSERT INTO emoji (id, "updatedAt", name, aliases, category, "publicUrl",
  "originalUrl", type, license, "isSensitive", "localOnly",
  "roleIdsThatCanBeUsedThisEmojiAsReaction", host, uri)
VALUES (sqlc.arg('id'), sqlc.arg('updated_at'), sqlc.arg('name'), sqlc.arg('aliases'),
  sqlc.arg('category'), sqlc.arg('public_url'), sqlc.arg('original_url'),
  sqlc.arg('type'), sqlc.arg('license'), sqlc.arg('is_sensitive'),
  sqlc.arg('local_only'), sqlc.arg('role_ids')::varchar(128)[], sqlc.arg('host'), sqlc.arg('uri'));

-- name: EmojiUpdate :exec
--
-- The flag of a column tells that the caller named it: a column that is
-- named is written as the caller named it, and a column that is not named
-- stays as the row holds it. A nullable column that the caller names as null
-- is cleared.
UPDATE emoji SET
  name = CASE WHEN sqlc.arg('given_name')::boolean THEN sqlc.narg('name')::text ELSE name END,
  category = CASE WHEN sqlc.arg('given_category')::boolean THEN sqlc.narg('category')::text ELSE category END,
  aliases = CASE WHEN sqlc.arg('given_aliases')::boolean THEN sqlc.narg('aliases')::text[] ELSE aliases END,
  license = CASE WHEN sqlc.arg('given_license')::boolean THEN sqlc.narg('license')::text ELSE license END,
  "isSensitive" = CASE WHEN sqlc.arg('given_is_sensitive')::boolean THEN sqlc.narg('is_sensitive')::boolean ELSE "isSensitive" END,
  "localOnly" = CASE WHEN sqlc.arg('given_local_only')::boolean THEN sqlc.narg('local_only')::boolean ELSE "localOnly" END,
  "originalUrl" = CASE WHEN sqlc.arg('given_original_url')::boolean THEN sqlc.narg('original_url')::text ELSE "originalUrl" END,
  "publicUrl" = CASE WHEN sqlc.arg('given_public_url')::boolean THEN sqlc.narg('public_url')::text ELSE "publicUrl" END,
  type = CASE WHEN sqlc.arg('given_type')::boolean THEN sqlc.narg('type')::text ELSE type END,
  "roleIdsThatCanBeUsedThisEmojiAsReaction" = CASE WHEN sqlc.arg('given_role_ids')::boolean THEN sqlc.narg('role_ids')::varchar(128)[] ELSE "roleIdsThatCanBeUsedThisEmojiAsReaction" END,
  "updatedAt" = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id') AND host IS NULL;

-- name: EmojiUpdateIfUnchanged :execrows
--
-- The write of a caller that names the moment it read the emoji: the row is
-- written only when nobody changed it since then, so that two administrators
-- who edit the same emoji cannot overwrite each other without noticing. A
-- NULL moment written by another caller matches no expectation.
--
-- The column is compared at the precision the caller can name. The client
-- reads the moment from the list, which writes milliseconds, so a comparison
-- of the whole column would refuse every write of a moment the caller read.
UPDATE emoji SET
  name = CASE WHEN sqlc.arg('given_name')::boolean THEN sqlc.narg('name')::text ELSE name END,
  category = CASE WHEN sqlc.arg('given_category')::boolean THEN sqlc.narg('category')::text ELSE category END,
  aliases = CASE WHEN sqlc.arg('given_aliases')::boolean THEN sqlc.narg('aliases')::text[] ELSE aliases END,
  license = CASE WHEN sqlc.arg('given_license')::boolean THEN sqlc.narg('license')::text ELSE license END,
  "isSensitive" = CASE WHEN sqlc.arg('given_is_sensitive')::boolean THEN sqlc.narg('is_sensitive')::boolean ELSE "isSensitive" END,
  "localOnly" = CASE WHEN sqlc.arg('given_local_only')::boolean THEN sqlc.narg('local_only')::boolean ELSE "localOnly" END,
  "originalUrl" = CASE WHEN sqlc.arg('given_original_url')::boolean THEN sqlc.narg('original_url')::text ELSE "originalUrl" END,
  "publicUrl" = CASE WHEN sqlc.arg('given_public_url')::boolean THEN sqlc.narg('public_url')::text ELSE "publicUrl" END,
  type = CASE WHEN sqlc.arg('given_type')::boolean THEN sqlc.narg('type')::text ELSE type END,
  "roleIdsThatCanBeUsedThisEmojiAsReaction" = CASE WHEN sqlc.arg('given_role_ids')::boolean THEN sqlc.narg('role_ids')::varchar(128)[] ELSE "roleIdsThatCanBeUsedThisEmojiAsReaction" END,
  "updatedAt" = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id') AND host IS NULL
  AND date_trunc('milliseconds', "updatedAt") IS NOT DISTINCT FROM
    date_trunc('milliseconds', sqlc.narg('expected_updated_at')::timestamptz);

-- name: EmojiCheckDuplicate :one
SELECT EXISTS (SELECT 1 FROM emoji WHERE name = sqlc.arg('name') AND host IS NULL);

-- name: EmojiDelete :exec
DELETE FROM emoji WHERE id = sqlc.arg('id') AND host IS NULL;

-- name: EmojiDeleteByName :exec
DELETE FROM emoji WHERE name = sqlc.arg('name') AND host IS NULL;

-- name: EmojiDeleteBulk :exec
DELETE FROM emoji WHERE id = ANY(sqlc.arg('ids')::text[]) AND host IS NULL;

-- name: EmojiOfIDs :many
SELECT * FROM emoji WHERE id = ANY(sqlc.arg('ids')::text[]) AND host IS NULL;

-- name: EmojiSetAliases :exec
UPDATE emoji SET aliases = sqlc.arg('aliases'), "updatedAt" = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id') AND host IS NULL;

-- name: EmojiSetAliasesBulk :exec
UPDATE emoji SET aliases = sqlc.arg('aliases'), "updatedAt" = sqlc.arg('updated_at')
WHERE id = ANY(sqlc.arg('ids')::text[]) AND host IS NULL;

-- name: EmojiSetCategoryBulk :exec
UPDATE emoji SET category = sqlc.arg('category'), "updatedAt" = sqlc.arg('updated_at')
WHERE id = ANY(sqlc.arg('ids')::text[]) AND host IS NULL;

-- name: EmojiSetLicenseBulk :exec
UPDATE emoji SET license = sqlc.arg('license'), "updatedAt" = sqlc.arg('updated_at')
WHERE id = ANY(sqlc.arg('ids')::text[]) AND host IS NULL;

-- name: EmojiRoles :many
SELECT id, name, "displayOrder" FROM role WHERE id = ANY(sqlc.arg('ids')::text[]);

-- name: EmojiFilterCount :one
--
-- The number of the emojis that the filters of the v2 list hold. A filter
-- that the caller does not name is null and keeps every emoji.
SELECT COUNT(*) FROM emoji
WHERE (sqlc.narg('updated_at_from')::date IS NULL OR CAST(emoji."updatedAt" AS DATE) >= sqlc.narg('updated_at_from')::date)
  AND (sqlc.narg('updated_at_to')::date IS NULL OR CAST(emoji."updatedAt" AS DATE) <= sqlc.narg('updated_at_to')::date)
  AND (sqlc.narg('names')::text[] IS NULL OR emoji.name ~~ ANY(sqlc.narg('names')::text[]))
  AND (NOT sqlc.arg('host_local')::boolean OR emoji.host IS NULL)
  AND (NOT sqlc.arg('host_remote')::boolean OR emoji.host IS NOT NULL)
  AND (sqlc.narg('hosts')::text[] IS NULL OR emoji.host ~~ ANY(sqlc.narg('hosts')::text[]))
  AND (sqlc.narg('uris')::text[] IS NULL OR emoji.uri ~~ ANY(sqlc.narg('uris')::text[]))
  AND (sqlc.narg('public_urls')::text[] IS NULL OR emoji."publicUrl" ~~ ANY(sqlc.narg('public_urls')::text[]))
  AND (sqlc.narg('types')::text[] IS NULL OR emoji.type ~~ ANY(sqlc.narg('types')::text[]))
  AND (sqlc.narg('aliases')::text[] IS NULL OR EXISTS (
    SELECT 1 FROM emoji subEmoji, unnest(subEmoji.aliases) AS alias
    WHERE subEmoji.id = emoji.id AND alias ~~ ANY(sqlc.narg('aliases')::text[])))
  AND (sqlc.narg('categories')::text[] IS NULL OR emoji.category ~~ ANY(sqlc.narg('categories')::text[]))
  AND (sqlc.narg('licenses')::text[] IS NULL OR emoji.license ~~ ANY(sqlc.narg('licenses')::text[]))
  AND (sqlc.narg('is_sensitive')::boolean IS NULL OR emoji."isSensitive" = sqlc.narg('is_sensitive')::boolean)
  AND (sqlc.narg('local_only')::boolean IS NULL OR emoji."localOnly" = sqlc.narg('local_only')::boolean)
  AND (sqlc.narg('role_ids')::text[] IS NULL OR emoji."roleIdsThatCanBeUsedThisEmojiAsReaction"::text[] && sqlc.narg('role_ids')::text[])
  AND (sqlc.narg('since_id')::text IS NULL OR emoji.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR emoji.id < sqlc.narg('until_id')::text);

-- name: EmojiFilterList :many
--
-- The page of the emojis that the filters of the v2 list hold. The keys of
-- the order are the ones the caller named, and the keys are read in the
-- order they are given: a key names one column and one direction, and the
-- column of a key that is not named is null for every row, which leaves the
-- order of the next key.
SELECT * FROM emoji
WHERE (sqlc.narg('updated_at_from')::date IS NULL OR CAST(emoji."updatedAt" AS DATE) >= sqlc.narg('updated_at_from')::date)
  AND (sqlc.narg('updated_at_to')::date IS NULL OR CAST(emoji."updatedAt" AS DATE) <= sqlc.narg('updated_at_to')::date)
  AND (sqlc.narg('names')::text[] IS NULL OR emoji.name ~~ ANY(sqlc.narg('names')::text[]))
  AND (NOT sqlc.arg('host_local')::boolean OR emoji.host IS NULL)
  AND (NOT sqlc.arg('host_remote')::boolean OR emoji.host IS NOT NULL)
  AND (sqlc.narg('hosts')::text[] IS NULL OR emoji.host ~~ ANY(sqlc.narg('hosts')::text[]))
  AND (sqlc.narg('uris')::text[] IS NULL OR emoji.uri ~~ ANY(sqlc.narg('uris')::text[]))
  AND (sqlc.narg('public_urls')::text[] IS NULL OR emoji."publicUrl" ~~ ANY(sqlc.narg('public_urls')::text[]))
  AND (sqlc.narg('types')::text[] IS NULL OR emoji.type ~~ ANY(sqlc.narg('types')::text[]))
  AND (sqlc.narg('aliases')::text[] IS NULL OR EXISTS (
    SELECT 1 FROM emoji subEmoji, unnest(subEmoji.aliases) AS alias
    WHERE subEmoji.id = emoji.id AND alias ~~ ANY(sqlc.narg('aliases')::text[])))
  AND (sqlc.narg('categories')::text[] IS NULL OR emoji.category ~~ ANY(sqlc.narg('categories')::text[]))
  AND (sqlc.narg('licenses')::text[] IS NULL OR emoji.license ~~ ANY(sqlc.narg('licenses')::text[]))
  AND (sqlc.narg('is_sensitive')::boolean IS NULL OR emoji."isSensitive" = sqlc.narg('is_sensitive')::boolean)
  AND (sqlc.narg('local_only')::boolean IS NULL OR emoji."localOnly" = sqlc.narg('local_only')::boolean)
  AND (sqlc.narg('role_ids')::text[] IS NULL OR emoji."roleIdsThatCanBeUsedThisEmojiAsReaction"::text[] && sqlc.narg('role_ids')::text[])
  AND (sqlc.narg('since_id')::text IS NULL OR emoji.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR emoji.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('sort1')::text = '+id' THEN emoji.id END ASC,
  CASE WHEN sqlc.arg('sort1')::text = '-id' THEN emoji.id END DESC,
  CASE WHEN sqlc.arg('sort1')::text = '+updatedAt' THEN emoji."updatedAt" END ASC,
  CASE WHEN sqlc.arg('sort1')::text = '-updatedAt' THEN emoji."updatedAt" END DESC,
  CASE WHEN sqlc.arg('sort1')::text = '+name' THEN emoji.name END ASC,
  CASE WHEN sqlc.arg('sort1')::text = '-name' THEN emoji.name END DESC,
  CASE WHEN sqlc.arg('sort1')::text = '+host' THEN emoji.host END ASC,
  CASE WHEN sqlc.arg('sort1')::text = '-host' THEN emoji.host END DESC,
  CASE WHEN sqlc.arg('sort1')::text = '+uri' THEN emoji.uri END ASC,
  CASE WHEN sqlc.arg('sort1')::text = '-uri' THEN emoji.uri END DESC,
  CASE WHEN sqlc.arg('sort1')::text = '+publicUrl' THEN emoji."publicUrl" END ASC,
  CASE WHEN sqlc.arg('sort1')::text = '-publicUrl' THEN emoji."publicUrl" END DESC,
  CASE WHEN sqlc.arg('sort1')::text = '+type' THEN emoji.type END ASC,
  CASE WHEN sqlc.arg('sort1')::text = '-type' THEN emoji.type END DESC,
  CASE WHEN sqlc.arg('sort1')::text = '+aliases' THEN emoji.aliases END ASC,
  CASE WHEN sqlc.arg('sort1')::text = '-aliases' THEN emoji.aliases END DESC,
  CASE WHEN sqlc.arg('sort1')::text = '+category' THEN emoji.category END ASC,
  CASE WHEN sqlc.arg('sort1')::text = '-category' THEN emoji.category END DESC,
  CASE WHEN sqlc.arg('sort1')::text = '+license' THEN emoji.license END ASC,
  CASE WHEN sqlc.arg('sort1')::text = '-license' THEN emoji.license END DESC,
  CASE WHEN sqlc.arg('sort1')::text = '+isSensitive' THEN emoji."isSensitive" END ASC,
  CASE WHEN sqlc.arg('sort1')::text = '-isSensitive' THEN emoji."isSensitive" END DESC,
  CASE WHEN sqlc.arg('sort1')::text = '+localOnly' THEN emoji."localOnly" END ASC,
  CASE WHEN sqlc.arg('sort1')::text = '-localOnly' THEN emoji."localOnly" END DESC,
  CASE WHEN sqlc.arg('sort1')::text = '+roleIdsThatCanBeUsedThisEmojiAsReaction' THEN emoji."roleIdsThatCanBeUsedThisEmojiAsReaction" END ASC,
  CASE WHEN sqlc.arg('sort1')::text = '-roleIdsThatCanBeUsedThisEmojiAsReaction' THEN emoji."roleIdsThatCanBeUsedThisEmojiAsReaction" END DESC,
  CASE WHEN sqlc.arg('sort2')::text = '+id' THEN emoji.id END ASC,
  CASE WHEN sqlc.arg('sort2')::text = '-id' THEN emoji.id END DESC,
  CASE WHEN sqlc.arg('sort2')::text = '+updatedAt' THEN emoji."updatedAt" END ASC,
  CASE WHEN sqlc.arg('sort2')::text = '-updatedAt' THEN emoji."updatedAt" END DESC,
  CASE WHEN sqlc.arg('sort2')::text = '+name' THEN emoji.name END ASC,
  CASE WHEN sqlc.arg('sort2')::text = '-name' THEN emoji.name END DESC,
  CASE WHEN sqlc.arg('sort2')::text = '+host' THEN emoji.host END ASC,
  CASE WHEN sqlc.arg('sort2')::text = '-host' THEN emoji.host END DESC,
  CASE WHEN sqlc.arg('sort2')::text = '+uri' THEN emoji.uri END ASC,
  CASE WHEN sqlc.arg('sort2')::text = '-uri' THEN emoji.uri END DESC,
  CASE WHEN sqlc.arg('sort2')::text = '+publicUrl' THEN emoji."publicUrl" END ASC,
  CASE WHEN sqlc.arg('sort2')::text = '-publicUrl' THEN emoji."publicUrl" END DESC,
  CASE WHEN sqlc.arg('sort2')::text = '+type' THEN emoji.type END ASC,
  CASE WHEN sqlc.arg('sort2')::text = '-type' THEN emoji.type END DESC,
  CASE WHEN sqlc.arg('sort2')::text = '+aliases' THEN emoji.aliases END ASC,
  CASE WHEN sqlc.arg('sort2')::text = '-aliases' THEN emoji.aliases END DESC,
  CASE WHEN sqlc.arg('sort2')::text = '+category' THEN emoji.category END ASC,
  CASE WHEN sqlc.arg('sort2')::text = '-category' THEN emoji.category END DESC,
  CASE WHEN sqlc.arg('sort2')::text = '+license' THEN emoji.license END ASC,
  CASE WHEN sqlc.arg('sort2')::text = '-license' THEN emoji.license END DESC,
  CASE WHEN sqlc.arg('sort2')::text = '+isSensitive' THEN emoji."isSensitive" END ASC,
  CASE WHEN sqlc.arg('sort2')::text = '-isSensitive' THEN emoji."isSensitive" END DESC,
  CASE WHEN sqlc.arg('sort2')::text = '+localOnly' THEN emoji."localOnly" END ASC,
  CASE WHEN sqlc.arg('sort2')::text = '-localOnly' THEN emoji."localOnly" END DESC,
  CASE WHEN sqlc.arg('sort2')::text = '+roleIdsThatCanBeUsedThisEmojiAsReaction' THEN emoji."roleIdsThatCanBeUsedThisEmojiAsReaction" END ASC,
  CASE WHEN sqlc.arg('sort2')::text = '-roleIdsThatCanBeUsedThisEmojiAsReaction' THEN emoji."roleIdsThatCanBeUsedThisEmojiAsReaction" END DESC,
  CASE WHEN sqlc.arg('sort3')::text = '+id' THEN emoji.id END ASC,
  CASE WHEN sqlc.arg('sort3')::text = '-id' THEN emoji.id END DESC,
  CASE WHEN sqlc.arg('sort3')::text = '+updatedAt' THEN emoji."updatedAt" END ASC,
  CASE WHEN sqlc.arg('sort3')::text = '-updatedAt' THEN emoji."updatedAt" END DESC,
  CASE WHEN sqlc.arg('sort3')::text = '+name' THEN emoji.name END ASC,
  CASE WHEN sqlc.arg('sort3')::text = '-name' THEN emoji.name END DESC,
  CASE WHEN sqlc.arg('sort3')::text = '+host' THEN emoji.host END ASC,
  CASE WHEN sqlc.arg('sort3')::text = '-host' THEN emoji.host END DESC,
  CASE WHEN sqlc.arg('sort3')::text = '+uri' THEN emoji.uri END ASC,
  CASE WHEN sqlc.arg('sort3')::text = '-uri' THEN emoji.uri END DESC,
  CASE WHEN sqlc.arg('sort3')::text = '+publicUrl' THEN emoji."publicUrl" END ASC,
  CASE WHEN sqlc.arg('sort3')::text = '-publicUrl' THEN emoji."publicUrl" END DESC,
  CASE WHEN sqlc.arg('sort3')::text = '+type' THEN emoji.type END ASC,
  CASE WHEN sqlc.arg('sort3')::text = '-type' THEN emoji.type END DESC,
  CASE WHEN sqlc.arg('sort3')::text = '+aliases' THEN emoji.aliases END ASC,
  CASE WHEN sqlc.arg('sort3')::text = '-aliases' THEN emoji.aliases END DESC,
  CASE WHEN sqlc.arg('sort3')::text = '+category' THEN emoji.category END ASC,
  CASE WHEN sqlc.arg('sort3')::text = '-category' THEN emoji.category END DESC,
  CASE WHEN sqlc.arg('sort3')::text = '+license' THEN emoji.license END ASC,
  CASE WHEN sqlc.arg('sort3')::text = '-license' THEN emoji.license END DESC,
  CASE WHEN sqlc.arg('sort3')::text = '+isSensitive' THEN emoji."isSensitive" END ASC,
  CASE WHEN sqlc.arg('sort3')::text = '-isSensitive' THEN emoji."isSensitive" END DESC,
  CASE WHEN sqlc.arg('sort3')::text = '+localOnly' THEN emoji."localOnly" END ASC,
  CASE WHEN sqlc.arg('sort3')::text = '-localOnly' THEN emoji."localOnly" END DESC,
  CASE WHEN sqlc.arg('sort3')::text = '+roleIdsThatCanBeUsedThisEmojiAsReaction' THEN emoji."roleIdsThatCanBeUsedThisEmojiAsReaction" END ASC,
  CASE WHEN sqlc.arg('sort3')::text = '-roleIdsThatCanBeUsedThisEmojiAsReaction' THEN emoji."roleIdsThatCanBeUsedThisEmojiAsReaction" END DESC,
  emoji.id ASC
LIMIT sqlc.arg('page_limit')::bigint
OFFSET sqlc.arg('page_offset')::bigint;

-- name: EmojisOfNames :many
SELECT name, "publicUrl", "originalUrl" FROM emoji
WHERE name = ANY(sqlc.arg('names')::text[]) AND host IS NULL;
