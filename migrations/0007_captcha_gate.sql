-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The open-screen captcha gate of the instance, which asks a browser that has
-- not opened the instance for a long time to pass the captcha before the
-- client boots.
ALTER TABLE meta ADD COLUMN "enableCaptchaGate" boolean NOT NULL DEFAULT true;
