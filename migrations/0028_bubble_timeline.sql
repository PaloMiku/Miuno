ALTER TABLE public.instance ADD COLUMN "isBubbled" boolean DEFAULT false NOT NULL;
ALTER TABLE public.meta ADD COLUMN "bubbleInstances" character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL;
