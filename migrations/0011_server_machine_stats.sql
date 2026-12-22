-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Server machine statistics are enabled by default so the server metric widget
-- and the serverStats stream have data on a fresh instance. Administrators can
-- still turn them off in the performance settings.

ALTER TABLE "meta" ALTER COLUMN "enableServerMachineStats" SET DEFAULT true;
