-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
SELECT count(*) FROM note WHERE "reactions" <> '{}'::jsonb;
