-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

ALTER TABLE public.novel_book
    ADD COLUMN cover_file_id character varying(32)
    REFERENCES public.drive_file(id) ON DELETE SET NULL;
