ALTER TABLE public.novel ADD COLUMN afterword text DEFAULT '' NOT NULL;

CREATE TABLE public.novel_afterword_reaction (
    novel_id character varying(32) NOT NULL REFERENCES public.novel(id) ON DELETE CASCADE,
    user_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    reaction character varying(128) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    PRIMARY KEY (novel_id, user_id)
);
CREATE INDEX novel_afterword_reaction_novel_idx ON public.novel_afterword_reaction (novel_id);
