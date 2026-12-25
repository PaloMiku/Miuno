-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Stable books for novels. Every work becomes a chapter of a book. Rows that
-- share an author and a non-empty series name are grouped into one book, while
-- each standalone work becomes a one-chapter book of its own. The legacy
-- novel.series column stays untouched so the existing APIs and links keep
-- their meaning, and renaming a book never detaches its chapters.

CREATE TABLE public.novel_book (
    id character varying(32) PRIMARY KEY,
    author_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    title character varying(150) NOT NULL,
    description character varying(2000) DEFAULT '' NOT NULL
);
CREATE INDEX novel_book_author_idx ON public.novel_book (author_id, id);

INSERT INTO public.novel_book (id, author_id, title, description)
SELECT min(id), author_id, series, ''
FROM public.novel
WHERE series <> ''
GROUP BY author_id, series;

INSERT INTO public.novel_book (id, author_id, title, description)
SELECT id, author_id, title, ''
FROM public.novel
WHERE series = '';

ALTER TABLE public.novel ADD COLUMN book_id character varying(32);

WITH mapping AS (
    SELECT n.id AS novel_id,
           CASE
               WHEN n.series = '' THEN n.id
               ELSE min(n.id) OVER (PARTITION BY n.author_id, n.series)
           END AS book_id
    FROM public.novel n
)
UPDATE public.novel n
SET book_id = mapping.book_id
FROM mapping
WHERE n.id = mapping.novel_id;

ALTER TABLE public.novel ALTER COLUMN book_id SET NOT NULL;
ALTER TABLE public.novel
    ADD FOREIGN KEY (book_id) REFERENCES public.novel_book(id) ON DELETE CASCADE;
CREATE INDEX novel_book_chapter_idx ON public.novel (book_id, id);

CREATE TABLE public.novel_bookshelf (
    id character varying(32) PRIMARY KEY,
    user_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    book_id character varying(32) NOT NULL REFERENCES public.novel_book(id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX novel_bookshelf_user_book_idx ON public.novel_bookshelf (user_id, book_id);
CREATE INDEX novel_bookshelf_user_idx ON public.novel_bookshelf (user_id, id DESC);

CREATE TABLE public.novel_reading_progress (
    user_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    chapter_id character varying(32) NOT NULL REFERENCES public.novel(id) ON DELETE CASCADE,
    book_id character varying(32) NOT NULL REFERENCES public.novel_book(id) ON DELETE CASCADE,
    position integer DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    PRIMARY KEY (user_id, chapter_id),
    CONSTRAINT novel_reading_progress_position_check CHECK (position >= 0 AND position <= 10000)
);
CREATE INDEX novel_reading_progress_book_idx
    ON public.novel_reading_progress (user_id, book_id, updated_at DESC);
