-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Give chapters and volumes an explicit per-book order and keep chapter
-- modification times for author catalog management.

ALTER TABLE public.novel_volume ADD COLUMN position integer;
UPDATE public.novel_volume v
SET position = ordered.rn
FROM (
    SELECT id, row_number() OVER (PARTITION BY book_id ORDER BY id)::integer AS rn
    FROM public.novel_volume
) ordered
WHERE v.id = ordered.id;
ALTER TABLE public.novel_volume ALTER COLUMN position SET DEFAULT 1;
ALTER TABLE public.novel_volume ALTER COLUMN position SET NOT NULL;
CREATE INDEX novel_volume_book_position_idx ON public.novel_volume (book_id, position, id);

ALTER TABLE public.novel ADD COLUMN position integer;
UPDATE public.novel n
SET position = ordered.rn
FROM (
    SELECT id, row_number() OVER (PARTITION BY book_id ORDER BY id)::integer AS rn
    FROM public.novel
) ordered
WHERE n.id = ordered.id;
ALTER TABLE public.novel ALTER COLUMN position SET DEFAULT 1;
ALTER TABLE public.novel ALTER COLUMN position SET NOT NULL;
CREATE INDEX novel_book_position_idx ON public.novel (book_id, position, id);
ALTER TABLE public.novel ADD COLUMN updated_at timestamp with time zone DEFAULT now() NOT NULL;
