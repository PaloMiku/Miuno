-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The lifetime of a passed open-screen captcha gate, in seconds. A null value
-- keeps the configured default of captcha.gateTtlSeconds.
ALTER TABLE "public"."meta" ADD COLUMN "captchaGateTtlSeconds" integer;
