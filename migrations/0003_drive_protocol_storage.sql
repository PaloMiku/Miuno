-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Select a built-in or compiled Drive backend and retain prior backend
-- settings so files already stored there remain readable after a switch.

ALTER TABLE public.meta
    ADD COLUMN IF NOT EXISTS "driveStorageBackend" character varying(64) DEFAULT '' NOT NULL,
    ADD COLUMN IF NOT EXISTS "driveStorageConfig" jsonb DEFAULT '{}'::jsonb NOT NULL,
    ADD COLUMN IF NOT EXISTS "drivePreviousStorage" jsonb DEFAULT '[]'::jsonb NOT NULL;
