-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
SELECT pg_advisory_xact_lock(hashtextextended('miuno:migrations', 0));
