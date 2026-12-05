-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

CREATE TABLE note_lottery_notification_outbox (
    id varchar(32) PRIMARY KEY,
    lottery_id varchar(32) NOT NULL REFERENCES public.note_lottery(id) ON DELETE RESTRICT,
    recipient_id varchar(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    event_type text NOT NULL CHECK (event_type IN ('winner', 'cancelled')),
    notification_id varchar(32) NOT NULL UNIQUE,
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    available_at timestamptz NOT NULL DEFAULT now(),
    claimed_until timestamptz,
    delivered_at timestamptz,
    last_error text,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (lottery_id, recipient_id, event_type)
);

CREATE INDEX note_lottery_notification_outbox_due_idx
    ON note_lottery_notification_outbox (available_at, created_at, id)
    WHERE delivered_at IS NULL;
