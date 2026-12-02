#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Runs one k6 scenario while capturing PostgreSQL and Redis deltas.
#
# .DESCRIPTION
# pg_stat_statements and Redis command counters are reset immediately before
# the warm-up. The files are named after the same service/endpoint/rate prefix
# as the k6 summaries, so each measurement can be traced back to its SQL and
# cache work.
#
# Environment:
#   DATABASE_URL, STATS_DIR, VALKEY_ADDR
# Arguments:
#   SERVICE ENDPOINT RATE REPETITIONS DURATION
set -eu

if [ "$#" -ne 5 ]; then
    printf 'usage: %s SERVICE ENDPOINT RATE REPETITIONS DURATION\n' "$0" >&2
    exit 2
fi

service=$1
endpoint=$2
rate=$3

: "${DATABASE_URL:?DATABASE_URL is required}"
: "${STATS_DIR:?STATS_DIR is required}"

valkey_addr=${VALKEY_ADDR:-127.0.0.1:56379}
valkey_host=${valkey_addr%:*}
valkey_port=${valkey_addr##*:}
mkdir -p "$STATS_DIR"
prefix="$STATS_DIR/${service}-${endpoint//\//_}-${rate}rps"

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -qAtc 'SELECT pg_stat_statements_reset()' >/dev/null
valkey-cli -h "$valkey_host" -p "$valkey_port" CONFIG RESETSTAT >/dev/null

bash "$(dirname "$0")/run-k6.sh" "$@"

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -qAtc "
    SELECT sum(calls), sum(total_exec_time), sum(rows),
           sum(shared_blks_hit), sum(shared_blks_read), sum(temp_blks_written)
    FROM pg_stat_statements
    WHERE dbid = (SELECT oid FROM pg_database WHERE datname = current_database())
" >"$prefix.pg-summary.txt"

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -qAtc "
    COPY (
        SELECT queryid, calls, total_exec_time, mean_exec_time, rows,
               shared_blks_hit, shared_blks_read, temp_blks_written, query
        FROM pg_stat_statements
        WHERE dbid = (SELECT oid FROM pg_database WHERE datname = current_database())
        ORDER BY total_exec_time DESC
        LIMIT 50
    ) TO STDOUT WITH (FORMAT csv, HEADER true)
" >"$prefix.pg-top.csv"

valkey-cli -h "$valkey_host" -p "$valkey_port" INFO commandstats >"$prefix.redis-commandstats.txt"
valkey-cli -h "$valkey_host" -p "$valkey_port" INFO stats >"$prefix.redis-stats.txt"

