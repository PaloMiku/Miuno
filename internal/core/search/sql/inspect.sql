-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
SELECT
  EXISTS (SELECT 1 FROM pg_extension WHERE extname = $1),
  EXISTS (
    SELECT 1 FROM pg_indexes
    WHERE schemaname = current_schema()
      AND tablename = 'note'
      AND indexdef LIKE '%USING pgroonga%'
  );
