-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		-- The clips, the antennas and the flash came back with 0055, 0056 and
		-- 0057, and 0037 is the migration that took them away. A published
		-- migration is only ever replayed against the schema it was written
		-- for, so the state before it is rebuilt here: the tables, the type
		-- of the antenna and the column go, and this file puts them back to
		-- let the migration take them away again.
		DROP TABLE IF EXISTS clip_favorite;
		DROP TABLE IF EXISTS clip_note;
		DROP TABLE IF EXISTS clip;
		DROP TABLE IF EXISTS antenna;
		DROP TYPE IF EXISTS antenna_src_enum;
		DROP TABLE IF EXISTS flash_like;
		DROP TABLE IF EXISTS flash;
		ALTER TABLE note DROP COLUMN IF EXISTS "clippedCount";

		DROP TABLE followed_tag;
		CREATE TYPE antenna_src_enum AS ENUM ('all');
		CREATE TABLE antenna (id text PRIMARY KEY);
		CREATE TABLE clip (id text PRIMARY KEY);
		CREATE TABLE clip_note (id text PRIMARY KEY);
		CREATE TABLE clip_favorite (id text PRIMARY KEY);
		CREATE TABLE flash (id text PRIMARY KEY);
		CREATE TABLE flash_like (id text PRIMARY KEY);
		ALTER TABLE note ADD COLUMN "clippedCount" smallint NOT NULL DEFAULT 0;
		INSERT INTO meta (id, policies) VALUES ('retired-meta', '{"antennaLimit":5,"clipLimit":10,"noteEachClipsLimit":20,"canImportAntennas":true,"pinLimit":3}');
		INSERT INTO "user" (id, username, "usernameLower", "updatedAt") VALUES ('kept-user', 'kept', 'kept', now());
		INSERT INTO note (id, "userId", visibility, text) VALUES ('kept-note', 'kept-user', 'public', 'kept');
		INSERT INTO antenna VALUES ('retired');
		INSERT INTO clip VALUES ('retired');
		INSERT INTO clip_note VALUES ('retired');
		INSERT INTO clip_favorite VALUES ('retired');
		INSERT INTO flash VALUES ('retired');
		INSERT INTO flash_like VALUES ('retired');