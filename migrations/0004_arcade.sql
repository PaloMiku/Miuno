-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

CREATE TABLE arcade_game (
    "userId" varchar(32) NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    game varchar(16) NOT NULL,
    revision integer NOT NULL DEFAULT 1,
    board jsonb NOT NULL,
    best integer NOT NULL DEFAULT 0,
    PRIMARY KEY ("userId", game)
);
CREATE INDEX arcade_ranking ON arcade_game (game, best DESC, "userId") WHERE best <> 0;
