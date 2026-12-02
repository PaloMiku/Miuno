-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
SELECT EXISTS (
  SELECT 1 FROM public."misskey_go_migrations" WHERE version = $1
);
