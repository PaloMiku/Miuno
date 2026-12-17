#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Runs one k6 scenario while capturing PostgreSQL, Redis and Go runtime deltas.
#
# .DESCRIPTION
# pg_stat_statements and Redis command counters are reset immediately before
# the warm-up. The lock sampler polls pg_stat_activity while the load runs and
# its own queries are excluded from the PostgreSQL summary. WAL deltas come
# from pg_stat_wal and include background activity; the per-statement WAL
# columns in pg_stat_statements are the query-attributed part. Go heap and GC
# come from an optional expvar endpoint (VARS_URL) and queue backlog from an
# optional Prometheus metrics endpoint (METRICS_URL).
#
# Environment:
#   DATABASE_URL, STATS_DIR, VALKEY_ADDR
#   VALKEY_PASSWORD (optional; passed to valkey-cli through REDISCLI_AUTH)
#   VARS_URL (optional; e.g. http://127.0.0.1:19465/debug/vars)
#   METRICS_URL (optional; e.g. http://127.0.0.1:9466/metrics)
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

. "$(dirname "$0")/lib.sh"

valkey_addr=${VALKEY_ADDR:-127.0.0.1:56379}
valkey_host=${valkey_addr%:*}
valkey_port=${valkey_addr##*:}
mkdir -p "$STATS_DIR"
prefix="$STATS_DIR/${service}-${endpoint//\//_}-${rate}rps"

bash "$(dirname "$0")/capture-meta.sh" "$prefix.meta.json" "$DATABASE_URL"

wal_before="$prefix.wal-before.txt"
wal_after="$prefix.wal-after.txt"
perf_pg_wal_snapshot "$DATABASE_URL" >"$wal_before"
deadlocks_before=$(perf_pg_deadlocks "$DATABASE_URL")

redis_memory_before="$prefix.redis-memory-before.txt"
redis_memory_after="$prefix.redis-memory-after.txt"
perf_valkey -h "$valkey_host" -p "$valkey_port" INFO memory >"$redis_memory_before"

go_before="$prefix.go-vars-before.json"
go_after="$prefix.go-vars-after.json"
perf_fetch_json "${VARS_URL:-}" "$go_before"

metrics_before="$prefix.metrics-before.txt"
metrics_after="$prefix.metrics-after.txt"
perf_fetch_metrics "${METRICS_URL:-}" "$metrics_before"

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -qAtc 'SELECT pg_stat_statements_reset()' >/dev/null
perf_valkey -h "$valkey_host" -p "$valkey_port" CONFIG RESETSTAT >/dev/null

lock_samples="$prefix.locks-samples.txt"
: >"$lock_samples"
lock_pid=
stop_lock_sampler() {
    if [ -n "${lock_pid:-}" ]; then
        kill "$lock_pid" 2>/dev/null || true
        wait "$lock_pid" 2>/dev/null || true
        lock_pid=
    fi
}
trap stop_lock_sampler EXIT

# The sampler is a best-effort observation of lock waits. Its queries are
# excluded from pg_stat_statements by lib.sh.
(
    while :; do
        timestamp=$(date +%s%3N)
        row=$(psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -qAtc "
            SELECT
                (SELECT count(*) FROM pg_stat_activity
                 WHERE datname = current_database() AND wait_event_type = 'Lock')
                || '|' ||
                (SELECT deadlocks FROM pg_stat_database
                 WHERE datname = current_database())
        " 2>/dev/null) || row='0|0'
        printf '%s|%s\n' "$timestamp" "$row" >>"$lock_samples"
        sleep 0.2
    done
) &
lock_pid=$!

bash "$(dirname "$0")/run-k6.sh" "$@"

stop_lock_sampler

perf_pg_statements_summary "$DATABASE_URL" >"$prefix.pg-summary.txt"
perf_pg_statements_top "$DATABASE_URL" >"$prefix.pg-top.csv"

perf_pg_wal_snapshot "$DATABASE_URL" >"$wal_after"
perf_wal_summary "$wal_before" "$wal_after" "$prefix.wal.txt"
deadlocks_after=$(perf_pg_deadlocks "$DATABASE_URL")
awk -F'|' -v before="$deadlocks_before" -v after="$deadlocks_after" '
    BEGIN {
        max = 0; waited = 0; samples = 0; total = 0
    }
    {
        samples++
        waiting = $2 + 0
        total += waiting
        if (waiting > max) max = waiting
        if (waiting > 0) waited++
    }
    END {
        printf "lock_samples=%d\n", samples
        printf "lock_waiting_max=%d\n", max
        printf "lock_waiting_samples=%d\n", waited
        printf "lock_waiting_sum=%d\n", total
        printf "deadlocks_before=%d\n", before + 0
        printf "deadlocks_after=%d\n", after + 0
        printf "deadlocks_delta=%d\n", after - before
    }
' "$lock_samples" >"$prefix.locks.txt"

perf_valkey -h "$valkey_host" -p "$valkey_port" INFO memory >"$redis_memory_after"
perf_redis_memory_summary "$redis_memory_before" "$redis_memory_after" "$prefix.redis-summary.txt"
perf_valkey -h "$valkey_host" -p "$valkey_port" INFO commandstats >"$prefix.redis-commandstats.txt"
perf_valkey -h "$valkey_host" -p "$valkey_port" INFO stats >"$prefix.redis-stats.txt"
awk -F'[:=,]' '
    /^cmdstat_/ {
        command = $1
        sub(/^cmdstat_/, "", command)
        calls = 0
        for (i = 2; i <= NF; i += 2) {
            if ($i == "calls") calls = $(i + 1) + 0
        }
        commands[command] = calls
        total += calls
    }
    END {
        printf "commands=%d\n", total
        for (command in commands) printf "%s=%d\n", command, commands[command]
    }
' "$prefix.redis-commandstats.txt" >"$prefix.redis-commands.txt"

perf_fetch_json "${VARS_URL:-}" "$go_after"
perf_go_runtime_summary "$go_before" "$go_after" "$prefix.go-runtime.json"

perf_fetch_metrics "${METRICS_URL:-}" "$metrics_after"
perf_queue_metrics_summary "$metrics_before" "$prefix.queue-before.txt"
perf_queue_metrics_summary "$metrics_after" "$prefix.queue-after.txt"

printf 'stats %s\n' "$prefix"
