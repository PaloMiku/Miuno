-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
SELECT reltuples::bigint
FROM pg_class
WHERE relname = $1
  AND relnamespace = (SELECT oid FROM pg_namespace WHERE nspname = $2);
