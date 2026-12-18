-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The icon and favicon of an instance hold URLs, and the forks of the
-- upstream backend widened them to 4096 characters. An instance of one of
-- them can hold an icon URL longer than 256 characters, which a copy into
-- this schema would refuse as too long for the column.

ALTER TABLE "instance" ALTER COLUMN "iconUrl" TYPE character varying(4096);
ALTER TABLE "instance" ALTER COLUMN "faviconUrl" TYPE character varying(4096);
