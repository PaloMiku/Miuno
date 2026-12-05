-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

ALTER TABLE public.note_lottery
    ADD COLUMN source_note_id character varying(32),
    ADD COLUMN beacon_round bigint,
    ADD COLUMN seed bytea,
    ADD COLUMN seed_commit character varying(64),
    ADD COLUMN participants_hash character varying(64),
    ADD COLUMN proof jsonb;

UPDATE public.note_lottery SET source_note_id = note_id WHERE source_note_id IS NULL;

ALTER TABLE public.note_lottery
    ADD CONSTRAINT note_lottery_beacon_round_check CHECK (beacon_round IS NULL OR beacon_round > 0),
    ADD CONSTRAINT note_lottery_seed_size_check CHECK (seed IS NULL OR octet_length(seed) = 32),
    ADD CONSTRAINT note_lottery_seed_commit_check CHECK (seed_commit IS NULL OR seed_commit ~ '^[0-9a-f]{64}$'),
    ADD CONSTRAINT note_lottery_participants_hash_check CHECK (participants_hash IS NULL OR participants_hash ~ '^[0-9a-f]{64}$'),
    ADD CONSTRAINT note_lottery_draw_proof_check CHECK (
        state <> 'drawn' OR seed IS NULL OR (proof IS NOT NULL AND participants_hash IS NOT NULL)
    );

CREATE INDEX note_lottery_frozen_due_idx ON public.note_lottery (ends_at, id) WHERE state = 'frozen';
