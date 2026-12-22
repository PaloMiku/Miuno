-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Durable summaries and append-only audit records for administrator-driven
-- local upgrades and rollbacks. The updater keeps the live local task state;
-- the core database keeps the records an administrator can inspect after a
-- core restart and an audit trail that cannot be rewritten.

CREATE TABLE public.updater_task (
    id varchar(32) NOT NULL,
    kind varchar(16) NOT NULL,
    state varchar(32) NOT NULL,
    "fromVersion" varchar(128) NOT NULL,
    "toVersion" varchar(128) NOT NULL,
    channel varchar(16) NOT NULL,
    "operatorId" varchar(32) NOT NULL,
    "manifestSha256" varchar(64) NOT NULL DEFAULT '',
    "packageSha256" varchar(64) NOT NULL DEFAULT '',
    "backupPath" text,
    "errorCode" varchar(128),
    "createdAt" timestamp with time zone NOT NULL,
    "updatedAt" timestamp with time zone NOT NULL,
    "startedAt" timestamp with time zone,
    "finishedAt" timestamp with time zone,
    CONSTRAINT updater_task_pkey PRIMARY KEY (id),
    CONSTRAINT updater_task_kind_check CHECK (kind IN ('upgrade', 'rollback')),
    CONSTRAINT updater_task_state_check CHECK (state IN (
        'pending', 'preparing', 'backing_up', 'downloading', 'verifying',
        'migrating', 'switching', 'verifying_health', 'succeeded',
        'failed', 'rolled_back'
    ))
);

CREATE INDEX updater_task_created_at_idx
    ON public.updater_task ("createdAt" DESC, id DESC);

CREATE UNIQUE INDEX updater_task_one_active_idx
    ON public.updater_task ((1))
    WHERE state NOT IN ('succeeded', 'failed', 'rolled_back');

CREATE TABLE public.updater_task_audit (
    id bigserial NOT NULL,
    "taskId" varchar(32) NOT NULL,
    "actorUserId" varchar(32),
    action varchar(64) NOT NULL,
    "fromState" varchar(32) NOT NULL DEFAULT '',
    "toState" varchar(32) NOT NULL,
    "errorCode" varchar(128),
    detail jsonb NOT NULL DEFAULT '{}'::jsonb,
    "createdAt" timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT updater_task_audit_pkey PRIMARY KEY (id),
    CONSTRAINT updater_task_audit_task_id_fkey FOREIGN KEY ("taskId")
        REFERENCES public.updater_task(id) ON DELETE RESTRICT
);

CREATE INDEX updater_task_audit_task_id_idx
    ON public.updater_task_audit ("taskId", "createdAt" DESC, id DESC);

CREATE FUNCTION public.updater_task_audit_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'updater_task_audit is append-only';
END;
$$;

CREATE TRIGGER updater_task_audit_no_update_delete
    BEFORE UPDATE OR DELETE ON public.updater_task_audit
    FOR EACH ROW EXECUTE FUNCTION public.updater_task_audit_append_only();
