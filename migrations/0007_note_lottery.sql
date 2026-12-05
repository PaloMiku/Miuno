-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

CREATE TABLE public.note_lottery (
    id character varying(32) PRIMARY KEY,
    note_id character varying(32) UNIQUE REFERENCES public.note(id) ON DELETE SET NULL,
    owner_id character varying(32) REFERENCES public."user"(id) ON DELETE SET NULL,
    state text NOT NULL DEFAULT 'open',
    winner_count integer NOT NULL,
    ends_at timestamp with time zone NOT NULL,
    frozen_at timestamp with time zone,
    drawn_at timestamp with time zone,
    cancelled_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT note_lottery_state_check
        CHECK (state IN ('open', 'frozen', 'drawn', 'cancelled')),
    CONSTRAINT note_lottery_winner_count_check CHECK (winner_count > 0),
    CONSTRAINT note_lottery_state_timestamps_check CHECK (
        (state = 'open' AND frozen_at IS NULL AND drawn_at IS NULL AND cancelled_at IS NULL)
        OR (state = 'frozen' AND frozen_at IS NOT NULL AND drawn_at IS NULL AND cancelled_at IS NULL)
        OR (state = 'drawn' AND frozen_at IS NOT NULL AND drawn_at IS NOT NULL AND cancelled_at IS NULL)
        OR (state = 'cancelled' AND frozen_at IS NULL AND drawn_at IS NULL AND cancelled_at IS NOT NULL)
    )
);

CREATE TABLE public.note_lottery_participant (
    lottery_id character varying(32) NOT NULL REFERENCES public.note_lottery(id) ON DELETE CASCADE,
    user_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    state text NOT NULL DEFAULT 'joined',
    joined_at timestamp with time zone NOT NULL DEFAULT now(),
    withdrawn_at timestamp with time zone,
    PRIMARY KEY (lottery_id, user_id),
    CONSTRAINT note_lottery_participant_state_check CHECK (
        (state = 'joined' AND withdrawn_at IS NULL)
        OR (state = 'withdrawn' AND withdrawn_at IS NOT NULL)
    )
);

CREATE TABLE public.note_lottery_snapshot_entry (
    lottery_id character varying(32) NOT NULL,
    user_id character varying(32) NOT NULL,
    position integer NOT NULL,
    PRIMARY KEY (lottery_id, user_id),
    CONSTRAINT note_lottery_snapshot_position_unique UNIQUE (lottery_id, position),
    CONSTRAINT note_lottery_snapshot_position_check CHECK (position > 0),
    FOREIGN KEY (lottery_id)
        REFERENCES public.note_lottery(id) ON DELETE CASCADE
);

CREATE TABLE public.note_lottery_winner (
    lottery_id character varying(32) NOT NULL,
    user_id character varying(32) NOT NULL,
    position integer NOT NULL,
    PRIMARY KEY (lottery_id, user_id),
    CONSTRAINT note_lottery_winner_position_unique UNIQUE (lottery_id, position),
    CONSTRAINT note_lottery_winner_position_check CHECK (position > 0),
    FOREIGN KEY (lottery_id, user_id)
        REFERENCES public.note_lottery_snapshot_entry(lottery_id, user_id) ON DELETE RESTRICT
);

CREATE TABLE public.note_lottery_audit (
    id character varying(32) PRIMARY KEY,
    lottery_id character varying(32) NOT NULL REFERENCES public.note_lottery(id) ON DELETE RESTRICT,
    actor_id character varying(32) REFERENCES public."user"(id) ON DELETE SET NULL,
    action text NOT NULL,
    payload jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE INDEX note_lottery_due_idx ON public.note_lottery (ends_at, id) WHERE state = 'open';
CREATE INDEX note_lottery_audit_lottery_idx ON public.note_lottery_audit (lottery_id, id);

CREATE FUNCTION public.note_lottery_immutable_row() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% rows are immutable', TG_TABLE_NAME USING ERRCODE = 'check_violation';
END;
$$;

CREATE TRIGGER note_lottery_snapshot_immutable
    BEFORE UPDATE OR DELETE ON public.note_lottery_snapshot_entry
    FOR EACH ROW EXECUTE FUNCTION public.note_lottery_immutable_row();

CREATE TRIGGER note_lottery_winner_immutable
    BEFORE UPDATE OR DELETE ON public.note_lottery_winner
    FOR EACH ROW EXECUTE FUNCTION public.note_lottery_immutable_row();

CREATE TRIGGER note_lottery_audit_immutable
    BEFORE UPDATE OR DELETE ON public.note_lottery_audit
    FOR EACH ROW EXECUTE FUNCTION public.note_lottery_immutable_row();
