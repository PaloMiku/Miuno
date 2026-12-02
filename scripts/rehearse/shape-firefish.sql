-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The shape of a Firefish: the schema of the fork of 2022.
--
-- The file is applied to the schema of the upstream backend
-- (schema/schema.sql), after the seed of the instance. It is the
-- shape of the fork and not the shape of a real instance of the fork: the
-- rehearsal proves what the copy does with a schema, not what a real fork
-- holds.

BEGIN;

-- The fork moved the reactions of a note out of the note and into the table of
-- the rows, and it keeps the time of a note that is not published yet.
ALTER TABLE note DROP COLUMN reactions;
ALTER TABLE note DROP COLUMN "reactionAndUserPairCache";
ALTER TABLE note ADD COLUMN "scheduledAt" timestamp with time zone;

-- The table of the fork that the port does not hold.
CREATE TABLE attestation_challenge (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "challenge" character varying(128) NOT NULL,
    "createdAt" timestamp with time zone NOT NULL,
    CONSTRAINT attestation_challenge_pkey PRIMARY KEY (id)
);

-- The bookkeeping of the migrations of the fork: the table is the one of the
-- upstream backend, and the rows are the ones of the fork.
DELETE FROM migrations;
INSERT INTO migrations (name, "timestamp") VALUES
    ('Init', 1000000000000),
    ('AddAttestationChallenge', 1600000000000),
    ('RemoveNoteReactionsCache', 1722346019160);

INSERT INTO attestation_challenge (id, "userId", "challenge", "createdAt")
SELECT 'attest00000000000000000001',
       id,
       'the-challenge-of-the-rehearsal',
       '2026-03-01T13:00:00Z'
FROM "user" WHERE host IS NULL ORDER BY id LIMIT 1;

-- Two of the notes wait for a time. They arrive published unless they are
-- written into the drafts of the port, and the time is in the future so that
-- the rehearsal finds them however late it runs.
UPDATE note SET "scheduledAt" = now() + interval '30 days'
WHERE id IN (SELECT id FROM note ORDER BY id DESC LIMIT 2);

COMMIT;
