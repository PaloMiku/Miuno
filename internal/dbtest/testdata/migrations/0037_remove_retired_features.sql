-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
-- Remove retired clips, antennas, and Play, including their saved contents.
DROP TABLE clip_favorite;
DROP TABLE clip_note;
DROP TABLE clip;
DROP TABLE antenna;
DROP TYPE antenna_src_enum;
DROP TABLE flash_like;
DROP TABLE flash;
ALTER TABLE note DROP COLUMN "clippedCount";

-- Mastodon tag following previously reused antennas. Keep it independent.
CREATE TABLE followed_tag (
    "userId" varchar(32) NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    name varchar(128) NOT NULL,
    PRIMARY KEY ("userId", name)
);

-- Retired role policy settings cannot affect any remaining feature.
UPDATE meta SET policies = policies - ARRAY['antennaLimit', 'clipLimit', 'noteEachClipsLimit', 'canImportAntennas']::text[];
UPDATE role SET policies = policies - ARRAY['antennaLimit', 'clipLimit', 'noteEachClipsLimit', 'canImportAntennas']::text[];
