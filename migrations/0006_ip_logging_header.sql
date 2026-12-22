-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The request header that carries the address of the caller behind a
-- reverse proxy. An instance that names no header reads X-Forwarded-For.

ALTER TABLE "meta" ADD COLUMN "ipLoggingHeader" text;
