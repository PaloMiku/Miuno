-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The version of the database of the instance.
--
-- The upstream implementation reads it from the server of the database with
-- packages/backend/src/server/api/endpoints/admin/server-info.ts.

-- name: ServerInfoDatabaseVersion :one
SELECT current_setting('server_version') AS version;
