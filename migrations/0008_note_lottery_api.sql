-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

ALTER TABLE public.note_lottery_participant
    ADD COLUMN credential character varying(64) NOT NULL DEFAULT '';
