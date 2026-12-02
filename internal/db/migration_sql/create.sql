-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
CREATE TABLE IF NOT EXISTS public."misskey_go_migrations" (
  version varchar(255) PRIMARY KEY,
  name varchar(255) NOT NULL,
  applied_at timestamptz NOT NULL DEFAULT now()
);
