DROP INDEX public.novel_comment_review_idx;
DROP INDEX public.novel_comment_review_user_idx;
ALTER TABLE public.novel_comment
    DROP CONSTRAINT novel_comment_kind_check,
    DROP CONSTRAINT novel_comment_target_check,
    DROP COLUMN rating,
    ADD COLUMN reply_id character varying(32) REFERENCES public.novel_comment(id) ON DELETE SET NULL;

-- Keep written chapter reviews as comments. Chapter scores do not rate the book.
DELETE FROM public.novel_comment WHERE kind = 'review' AND btrim(body) = '';
UPDATE public.novel_comment SET kind = 'chapter' WHERE kind = 'review';

ALTER TABLE public.novel_comment
    ADD CONSTRAINT novel_comment_target_check CHECK (
        (kind = 'book' AND chapter_id IS NULL AND paragraph_index IS NULL)
        OR (kind = 'paragraph' AND chapter_id IS NOT NULL AND paragraph_index IS NOT NULL)
        OR (kind = 'chapter' AND chapter_id IS NOT NULL AND paragraph_index IS NULL)
    );
CREATE INDEX novel_comment_chapter_idx ON public.novel_comment (chapter_id, id DESC) WHERE kind = 'chapter';
CREATE INDEX novel_comment_reply_idx ON public.novel_comment (reply_id) WHERE reply_id IS NOT NULL;

CREATE TABLE public.novel_comment_like (
    comment_id character varying(32) NOT NULL REFERENCES public.novel_comment(id) ON DELETE CASCADE,
    user_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    PRIMARY KEY (comment_id, user_id)
);
CREATE INDEX novel_comment_like_user_idx ON public.novel_comment_like (user_id);

CREATE TABLE public.novel_book_rating (
    book_id character varying(32) NOT NULL REFERENCES public.novel_book(id) ON DELETE CASCADE,
    user_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    rating smallint NOT NULL CHECK (rating BETWEEN 1 AND 5),
    PRIMARY KEY (book_id, user_id)
);
CREATE INDEX novel_book_rating_user_idx ON public.novel_book_rating (user_id);
