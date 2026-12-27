-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The emojis an account never wants to receive as reactions.

ALTER TABLE user_profile
    ADD COLUMN "hardMutedEmojis" jsonb DEFAULT '[]'::jsonb NOT NULL;
