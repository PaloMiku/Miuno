-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

CREATE SCHEMA catalog_fixture;
CREATE TYPE catalog_fixture.test_status AS ENUM ('draft', 'published');
CREATE TABLE catalog_fixture.example (
    id varchar(12) PRIMARY KEY,
    optional text,
    amount integer NOT NULL DEFAULT 7,
    calculated integer GENERATED ALWAYS AS (amount + 1) STORED,
    happened_at timestamptz(3)
);
CREATE TABLE catalog_fixture.child (
    first integer,
    second integer,
    parent_id varchar(12) REFERENCES catalog_fixture.example(id),
    PRIMARY KEY (first, second)
);
