-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
CREATE TABLE public.fixture (
    id character varying(32) NOT NULL,
    unique_temp___read character varying[] NOT NULL,
    uniques character varying(32),
    checkSum character varying(32),
    primaryKey character varying(32),
    "constraint" character varying(32),
    "exclude" character varying(32),
    "uniqueId" character varying(32),
    CONSTRAINT "fixture_pkey" PRIMARY KEY (id),
    UNIQUE (uniques),
    UNIQUE NULLS NOT DISTINCT ("uniqueId"),
    CHECK (checkSum <> ''),
    FOREIGN KEY ("uniqueId") REFERENCES public.other (id),
    EXCLUDE USING gist ("uniqueId" WITH =)
);
