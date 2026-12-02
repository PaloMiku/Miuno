-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

-- name: PortMigrateCatalogTables :many
SELECT table_name::text
FROM information_schema.tables
WHERE table_schema = sqlc.arg(schema_name)::text AND table_type = 'BASE TABLE';

-- name: PortMigrateCatalogColumns :many
SELECT table_name::text, column_name::text, data_type::text, udt_name::text,
       COALESCE(character_maximum_length, 0)::int AS char_max,
       COALESCE(datetime_precision, 0)::int AS precision,
       is_nullable::text,
       CAST(column_default IS NOT NULL AS boolean) AS has_default,
       CAST(is_generated = 'ALWAYS' AS boolean) AS generated
FROM information_schema.columns
WHERE table_schema = sqlc.arg(schema_name)::text
ORDER BY table_name, ordinal_position;

-- name: PortMigrateCatalogForeignKeys :many
SELECT tc.table_name::text AS table_name, ccu.table_name::text AS parent_table
FROM information_schema.table_constraints tc
JOIN information_schema.constraint_column_usage ccu
  ON ccu.constraint_schema = tc.constraint_schema
 AND ccu.constraint_name = tc.constraint_name
WHERE tc.constraint_type = 'FOREIGN KEY' AND tc.table_schema = sqlc.arg(schema_name)::text;

-- name: PortMigrateCatalogForeignKeyColumns :many
SELECT DISTINCT tc.table_name::text AS table_name, kcu.column_name::text AS column_name,
       ccu.table_name::text AS parent_table
FROM information_schema.table_constraints tc
JOIN information_schema.key_column_usage kcu
  ON kcu.constraint_schema = tc.constraint_schema
 AND kcu.constraint_name = tc.constraint_name
JOIN information_schema.constraint_column_usage ccu
  ON ccu.constraint_schema = tc.constraint_schema
 AND ccu.constraint_name = tc.constraint_name
WHERE tc.constraint_type = 'FOREIGN KEY' AND tc.table_schema = sqlc.arg(schema_name)::text;

-- name: PortMigrateCatalogPrimaryKeys :many
SELECT tc.table_name::text AS table_name, kcu.column_name::text AS column_name
FROM information_schema.table_constraints tc
JOIN information_schema.key_column_usage kcu
  ON kcu.constraint_schema = tc.constraint_schema
 AND kcu.constraint_name = tc.constraint_name
WHERE tc.constraint_type = 'PRIMARY KEY' AND tc.table_schema = sqlc.arg(schema_name)::text
ORDER BY tc.table_name, kcu.ordinal_position;

-- name: PortMigrateCatalogHasTable :one
SELECT EXISTS (
    SELECT 1 FROM information_schema.tables
    WHERE table_schema = sqlc.arg(schema_name)::text AND table_name = sqlc.arg(table_name)::text
);

-- name: PortMigrateCatalogHasColumn :one
SELECT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = sqlc.arg(schema_name)::text
      AND table_name = sqlc.arg(table_name)::text
      AND column_name = sqlc.arg(column_name)::text
);
