-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
-- Under the migration lock, the ledger is the only application object
-- allowed to depend directly on the public namespace before installation.
SELECT EXISTS (SELECT FROM public.misskey_go_migrations),
       EXISTS (
           SELECT FROM pg_catalog.pg_namespace
           WHERE nspname NOT IN ('public', 'information_schema') AND nspname !~ '^pg_'
           UNION ALL
           SELECT FROM pg_catalog.pg_depend
           WHERE refclassid = 'pg_namespace'::regclass
             AND refobjid = 'public'::regnamespace
             AND NOT (classid = 'pg_class'::regclass
                      AND objid = 'public.misskey_go_migrations'::regclass)
       );
