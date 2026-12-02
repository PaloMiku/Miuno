-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The shape of a Sharkey: the schema of the upstream backend with the
-- additions of the fork.
--
-- The file is applied to the schema of the upstream backend
-- (schema/schema.sql), after the seed of the instance. It is the
-- shape of the fork and not the shape of a real instance of the fork: the
-- rehearsal proves what the copy does with a schema, not what a real fork
-- holds.

BEGIN;

-- The additions of the fork that are columns.
ALTER TABLE "user" ADD COLUMN "descriptionText" text;
ALTER TABLE access_token ADD COLUMN "rank" integer;

-- The table of the fork that the port does not hold.
CREATE TABLE listenbrainz (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    endpoint character varying(512),
    token character varying(512),
    CONSTRAINT listenbrainz_pkey PRIMARY KEY (id)
);

-- The history of the edits of a note: the fork holds a column that the port
-- does not.
CREATE TABLE note_edit (
    id character varying(32) NOT NULL,
    "noteId" character varying(32) NOT NULL,
    text text,
    cw character varying(512),
    "fileIds" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    "updatedAt" timestamp with time zone NOT NULL,
    poll jsonb,
    CONSTRAINT note_edit_pkey PRIMARY KEY (id),
    CONSTRAINT note_edit_note_fkey FOREIGN KEY ("noteId") REFERENCES note(id) ON DELETE CASCADE
);

-- The bookkeeping of the migrations of the fork: the table is the one of the
-- upstream backend, and the rows are the ones of the fork.
DELETE FROM migrations;
INSERT INTO migrations (name, "timestamp") VALUES
    ('Init', 1000000000000),
    ('AddListenbrainz', 1700000000000),
    ('FollowApprovalByAccountAge', 1775247308851);

INSERT INTO listenbrainz (id, "userId", endpoint, token)
SELECT 'listen' || lpad((row_number() OVER (ORDER BY id))::text, 20, '0'),
       id,
       'https://listenbrainz.example/user/' || username,
       'token-' || username
FROM "user" WHERE host IS NULL;

INSERT INTO note_edit (id, "noteId", text, cw, "fileIds", "updatedAt", poll)
SELECT 'edit' || lpad((row_number() OVER (ORDER BY id))::text, 20, '0'),
       id,
       text || ' (edited)',
       NULL,
       '{}'::character varying[],
       '2026-03-02T12:00:00Z',
       '{"choices":["a"],"votes":[1]}'::jsonb
FROM note ORDER BY id LIMIT 2;

COMMIT;
