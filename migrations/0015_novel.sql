-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

CREATE TABLE public.novel (
    id character varying(32) PRIMARY KEY,
    author_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    title character varying(150) NOT NULL,
    series character varying(100) DEFAULT '' NOT NULL,
    body text NOT NULL,
    draft boolean NOT NULL
);
CREATE INDEX novel_author_idx ON public.novel (author_id, id);
CREATE INDEX novel_public_idx ON public.novel (id) WHERE NOT draft;
