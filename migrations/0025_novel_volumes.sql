CREATE TABLE public.novel_volume (
    id character varying(32) PRIMARY KEY,
    author_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    book_id character varying(32) NOT NULL REFERENCES public.novel_book(id) ON DELETE CASCADE,
    title character varying(150) NOT NULL
);
CREATE INDEX novel_volume_book_idx ON public.novel_volume (book_id, id);
CREATE INDEX novel_volume_author_idx ON public.novel_volume (author_id, id);

ALTER TABLE public.novel
    ADD COLUMN volume_id character varying(32) REFERENCES public.novel_volume(id) ON DELETE SET NULL;
CREATE INDEX novel_volume_chapter_idx ON public.novel (volume_id, id);
