-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

UPDATE blog_federation_event SET "leaseUntil" = now() - interval '1 second' WHERE "leaseToken" IS NULL;
