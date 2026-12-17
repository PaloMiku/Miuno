-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The durable version of the settings of the instance that the shared cache
-- uses to invalidate the old values.

-- name: MetaConfigVersion :one
SELECT "configVersion"
FROM meta
ORDER BY id DESC
LIMIT 1;
