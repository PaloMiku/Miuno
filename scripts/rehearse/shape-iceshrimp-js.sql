-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The shape of an Iceshrimp-JS: the schema of the upstream backend with the
-- additions of the fork.
--
-- The file is applied to the schema of the upstream backend
-- (schema/schema.sql), after the seed of the instance. It is the
-- shape of the fork and not the shape of a real instance of the fork: the
-- rehearsal proves what the copy does with a schema, not what a real fork
-- holds.

BEGIN;

-- The fork keeps the counts of the reactions of a note and drops the cache of
-- the pairs of the account and the reaction.
ALTER TABLE note DROP COLUMN "reactionAndUserPairCache";

-- The tables of the fork that the port does not hold.
CREATE TABLE bite (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "noteId" character varying(32) NOT NULL,
    "createdAt" timestamp with time zone NOT NULL,
    CONSTRAINT bite_pkey PRIMARY KEY (id)
);
CREATE TABLE interaction_stamp (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "noteId" character varying(32) NOT NULL,
    "reaction" character varying(128) NOT NULL,
    "createdAt" timestamp with time zone NOT NULL,
    CONSTRAINT interaction_stamp_pkey PRIMARY KEY (id)
);
CREATE TABLE html_note_cache_entry (
    id character varying(32) NOT NULL,
    "noteId" character varying(32) NOT NULL,
    html text,
    "createdAt" timestamp with time zone NOT NULL,
    CONSTRAINT html_note_cache_entry_pkey PRIMARY KEY (id)
);
CREATE TABLE oauth_app (
    id character varying(32) NOT NULL,
    name character varying(128) NOT NULL,
    "createdAt" timestamp with time zone NOT NULL,
    CONSTRAINT oauth_app_pkey PRIMARY KEY (id)
);
CREATE TABLE oauth_token (
    id character varying(32) NOT NULL,
    "appId" character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    token character varying(128) NOT NULL,
    "createdAt" timestamp with time zone NOT NULL,
    CONSTRAINT oauth_token_pkey PRIMARY KEY (id)
);

-- The history of the edits of a note: the fork holds the six columns of the
-- port.
CREATE TABLE note_edit (
    id character varying(32) NOT NULL,
    "noteId" character varying(32) NOT NULL,
    text text,
    cw character varying(512),
    "fileIds" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    "updatedAt" timestamp with time zone NOT NULL,
    CONSTRAINT note_edit_pkey PRIMARY KEY (id),
    CONSTRAINT note_edit_note_fkey FOREIGN KEY ("noteId") REFERENCES note(id) ON DELETE CASCADE
);

-- The bookkeeping of the migrations of the fork: the table is the one of the
-- upstream backend, and the rows are the ones of the fork.
DELETE FROM migrations;
INSERT INTO migrations (name, "timestamp") VALUES
    ('Init', 1000000000000),
    ('AddBite', 1690000000000),
    ('NoSigninHeaders', 1792368896983);

INSERT INTO bite (id, "userId", "noteId", "createdAt")
SELECT 'bite' || lpad((row_number() OVER (ORDER BY u.id))::text, 20, '0'),
       u.id,
       n.id,
       '2026-03-01T13:00:00Z'
FROM "user" u CROSS JOIN LATERAL (SELECT id FROM note ORDER BY id LIMIT 1) n
WHERE u.host IS NULL;

INSERT INTO interaction_stamp (id, "userId", "noteId", reaction, "createdAt")
SELECT 'stamp' || lpad((row_number() OVER (ORDER BY u.id))::text, 18, '0'),
       u.id,
       n.id,
       '👍',
       '2026-03-01T13:00:00Z'
FROM "user" u CROSS JOIN LATERAL (SELECT id FROM note ORDER BY id LIMIT 1) n
WHERE u.host IS NULL;

INSERT INTO html_note_cache_entry (id, "noteId", html, "createdAt")
SELECT 'html000000000000000000001', n.id, '<p>the note of the rehearsal</p>', '2026-03-01T13:00:00Z'
FROM (SELECT id FROM note ORDER BY id LIMIT 1) n;

INSERT INTO oauth_app (id, name, "createdAt")
VALUES ('oauthapp000000000000000001', 'the application of the rehearsal', '2026-03-01T13:00:00Z');

INSERT INTO oauth_token (id, "appId", "userId", token, "createdAt")
SELECT 'oauthtoken00000000000000001',
       'oauthapp000000000000000001',
       id,
       'oauth-token-of-the-rehearsal',
       '2026-03-01T13:00:00Z'
FROM "user" WHERE host IS NULL ORDER BY id LIMIT 1;

INSERT INTO note_edit (id, "noteId", text, cw, "fileIds", "updatedAt")
SELECT 'edit' || lpad((row_number() OVER (ORDER BY id))::text, 20, '0'),
       id,
       text || ' (edited)',
       NULL,
       '{}'::character varying[],
       '2026-03-02T12:00:00Z'
FROM note ORDER BY id LIMIT 2;

COMMIT;
