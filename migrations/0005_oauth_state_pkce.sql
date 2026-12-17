-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

ALTER TABLE oauth_state
    ADD COLUMN "codeVerifier" character varying(128) NOT NULL DEFAULT '';
