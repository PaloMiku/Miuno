-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
SELECT shobj_description(oid, 'pg_database') FROM pg_database WHERE datname = $1;
