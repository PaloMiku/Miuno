-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

ALTER TABLE "public"."following" ADD COLUMN "requestId" character varying(512);

COMMENT ON COLUMN "public"."following"."requestId" IS 'id of Follow Activity.';
