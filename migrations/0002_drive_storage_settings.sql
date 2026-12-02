-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The Drive storage settings move out of the local configuration into the
-- settings of the instance, so an operator can change them without a restart.
-- The defaults keep the behaviour of an instance that never changed them.

ALTER TABLE public.meta
    ADD COLUMN IF NOT EXISTS "driveFolder" character varying(2048) DEFAULT './files/' NOT NULL,
    ADD COLUMN IF NOT EXISTS "driveBaseUrl" character varying(2048),
    ADD COLUMN IF NOT EXISTS "driveAllowNonDurableWrites" boolean DEFAULT false NOT NULL,
    ADD COLUMN IF NOT EXISTS "drivePreviousFolders" character varying(2048)[] DEFAULT '{}'::character varying[] NOT NULL,
    ADD COLUMN IF NOT EXISTS "drivePreviousS3" jsonb DEFAULT '[]'::jsonb NOT NULL;
