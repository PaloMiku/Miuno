CREATE TABLE public.novel_comment (
    id character varying(32) PRIMARY KEY,
    user_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    book_id character varying(32) NOT NULL REFERENCES public.novel_book(id) ON DELETE CASCADE,
    chapter_id character varying(32) REFERENCES public.novel(id) ON DELETE CASCADE,
    kind character varying(16) NOT NULL,
    paragraph_index integer,
    rating smallint,
    body text DEFAULT '' NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT novel_comment_kind_check CHECK (kind IN ('book', 'paragraph', 'review')),
    CONSTRAINT novel_comment_body_check CHECK (char_length(body) <= 2000),
    CONSTRAINT novel_comment_paragraph_check CHECK (paragraph_index IS NULL OR paragraph_index >= 0),
    CONSTRAINT novel_comment_rating_check CHECK (rating IS NULL OR (rating >= 1 AND rating <= 5)),
    CONSTRAINT novel_comment_target_check CHECK (
        (kind = 'book' AND chapter_id IS NULL AND paragraph_index IS NULL AND rating IS NULL)
        OR (kind = 'paragraph' AND chapter_id IS NOT NULL AND paragraph_index IS NOT NULL AND rating IS NULL)
        OR (kind = 'review' AND chapter_id IS NOT NULL AND paragraph_index IS NULL AND rating IS NOT NULL)
    )
);
CREATE INDEX novel_comment_book_idx ON public.novel_comment (book_id, id DESC) WHERE kind = 'book';
CREATE INDEX novel_comment_paragraph_idx ON public.novel_comment (chapter_id, paragraph_index, id) WHERE kind = 'paragraph';
CREATE INDEX novel_comment_review_idx ON public.novel_comment (chapter_id, id DESC) WHERE kind = 'review';
CREATE UNIQUE INDEX novel_comment_review_user_idx ON public.novel_comment (user_id, chapter_id) WHERE kind = 'review';
CREATE INDEX novel_comment_user_idx ON public.novel_comment (user_id, id DESC);
