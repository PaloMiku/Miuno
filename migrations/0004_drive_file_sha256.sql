-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Store a collision-resistant content identity for new Drive files. Legacy
-- rows keep an empty digest until their bytes are verified by a later read.

ALTER TABLE public.drive_file
    ADD COLUMN IF NOT EXISTS sha256 character varying(64) NOT NULL DEFAULT '';

COMMENT ON COLUMN public.drive_file.sha256 IS 'The SHA-256 digest of the DriveFile contents, encoded as lowercase hexadecimal.';

CREATE UNIQUE INDEX IF NOT EXISTS drive_file_sha256_user_unique
    ON public.drive_file (sha256, "userId")
    WHERE "userId" IS NOT NULL AND sha256 <> '' AND "isLink" = FALSE;
