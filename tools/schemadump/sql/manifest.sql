-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
-- Use installation time for applied_at, never the time the artifact was built.
SELECT string_agg(format(
    'INSERT INTO public.misskey_go_migrations (version, name) VALUES (%L, %L);',
    version, name), E'\n' ORDER BY version)
FROM public.misskey_go_migrations;
