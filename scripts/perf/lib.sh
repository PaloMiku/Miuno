#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# Shared metric capture helpers for the performance scripts.
#
# The helpers never print credentials. VALKEY_PASSWORD is passed to valkey-cli
# through REDISCLI_AUTH. The SQL helpers exclude the sampler queries that
# run-with-stats.sh issues while the measured load runs.

perf_valkey() {
    if [ -n "${VALKEY_PASSWORD:-}" ]; then
        REDISCLI_AUTH="$VALKEY_PASSWORD" valkey-cli "$@"
    else
        valkey-cli "$@"
    fi
}

perf_pg_statements_summary() {
    psql "$1" -v ON_ERROR_STOP=1 -qAtc "
        SELECT sum(calls), sum(total_exec_time), sum(rows),
               sum(shared_blks_hit), sum(shared_blks_read), sum(temp_blks_written),
               sum(wal_records), sum(wal_fpi), sum(wal_bytes)
        FROM pg_stat_statements
        WHERE dbid = (SELECT oid FROM pg_database WHERE datname = current_database())
          AND query NOT ILIKE '%FROM pg_stat_activity%'
          AND query NOT ILIKE '%FROM pg_stat_database%'
    "
}

perf_pg_statements_top() {
    psql "$1" -v ON_ERROR_STOP=1 -qAtc "
        COPY (
            SELECT queryid, calls, total_exec_time, mean_exec_time, rows,
                   shared_blks_hit, shared_blks_read, temp_blks_written,
                   wal_records, wal_fpi, wal_bytes, query
            FROM pg_stat_statements
            WHERE dbid = (SELECT oid FROM pg_database WHERE datname = current_database())
              AND query NOT ILIKE '%FROM pg_stat_activity%'
              AND query NOT ILIKE '%FROM pg_stat_database%'
            ORDER BY total_exec_time DESC
            LIMIT 50
        ) TO STDOUT WITH (FORMAT csv, HEADER true)
    "
}

perf_pg_wal_snapshot() {
    psql "$1" -v ON_ERROR_STOP=1 -qAtc "
        SELECT wal_records, wal_fpi, wal_bytes FROM pg_stat_wal
    "
}

perf_pg_deadlocks() {
    psql "$1" -v ON_ERROR_STOP=1 -qAtc "
        SELECT COALESCE(deadlocks, 0) FROM pg_stat_database WHERE datname = current_database()
    "
}

perf_wal_summary() {
    local before=$1 after=$2 out=$3
    awk -F'|' -v out="$out" '
        NR == FNR { br = $1 + 0; bf = $2 + 0; bb = $3 + 0; next }
        {
            ar = $1 + 0; af = $2 + 0; ab = $3 + 0
            printf "wal_records_before=%d\n", br
            printf "wal_records_after=%d\n", ar
            printf "wal_records_delta=%d\n", ar - br
            printf "wal_fpi_before=%d\n", bf
            printf "wal_fpi_after=%d\n", af
            printf "wal_fpi_delta=%d\n", af - bf
            printf "wal_bytes_before=%s\n", bb
            printf "wal_bytes_after=%s\n", ab
            printf "wal_bytes_delta=%s\n", ab - bb
        }
    ' "$before" "$after" >"$out"
}

perf_fetch_json() {
    local url=$1 out=$2
    if [ -z "$url" ]; then
        printf 'skipped\n' >"$out"
        return 0
    fi
    if ! curl -fsS "$url" >"$out" 2>/dev/null; then
        printf 'unavailable\n' >"$out"
    fi
}

perf_go_runtime_summary() {
    local before=$1 after=$2 out=$3
    if ! jq -e . "$before" >/dev/null 2>&1 || ! jq -e . "$after" >/dev/null 2>&1; then
        jq -n '{
            available: false,
            before: "unavailable or skipped",
            after: "unavailable or skipped"
        }' >"$out"
        return 0
    fi
    jq -n --slurpfile b "$before" --slurpfile a "$after" '
        def alloc($s): $s[0].memstats.Alloc // 0;
        def heapAlloc($s): $s[0].memstats.HeapAlloc // 0;
        def heapInuse($s): $s[0].memstats.HeapInuse // 0;
        def sysBytes($s): $s[0].memstats.Sys // 0;
        def totalAlloc($s): $s[0].memstats.TotalAlloc // 0;
        def numGC($s): $s[0].memstats.NumGC // 0;
        def pauseNs($s): $s[0].memstats.PauseTotalNs // 0;
        def goroutines($s): $s[0].goroutines // $s[0].memstats.NumGoroutine // 0;
        {
            available: true,
            before: {
                allocBytes: alloc($b),
                heapAllocBytes: heapAlloc($b),
                heapInuseBytes: heapInuse($b),
                sysBytes: sysBytes($b),
                totalAllocBytes: totalAlloc($b),
                numGC: numGC($b),
                pauseTotalNs: pauseNs($b),
                goroutines: goroutines($b)
            },
            after: {
                allocBytes: alloc($a),
                heapAllocBytes: heapAlloc($a),
                heapInuseBytes: heapInuse($a),
                sysBytes: sysBytes($a),
                totalAllocBytes: totalAlloc($a),
                numGC: numGC($a),
                pauseTotalNs: pauseNs($a),
                goroutines: goroutines($a)
            },
            delta: {
                allocBytes: (alloc($a) - alloc($b)),
                heapAllocBytes: (heapAlloc($a) - heapAlloc($b)),
                heapInuseBytes: (heapInuse($a) - heapInuse($b)),
                sysBytes: (sysBytes($a) - sysBytes($b)),
                totalAllocBytes: (totalAlloc($a) - totalAlloc($b)),
                numGC: (numGC($a) - numGC($b)),
                pauseMs: ((pauseNs($a) - pauseNs($b)) / 1000000),
                goroutinesEnd: goroutines($a)
            }
        }
    ' >"$out"
}

perf_redis_metric() {
    local file=$1 name=$2
    awk -F: -v key="$name" '$1 == key { gsub("\r", "", $2); print $2; exit }' "$file"
}

perf_redis_memory_summary() {
    local before=$1 after=$2 out=$3
    {
        printf 'used_memory_before=%s\n' "$(perf_redis_metric "$before" used_memory)"
        printf 'used_memory_after=%s\n' "$(perf_redis_metric "$after" used_memory)"
        printf 'used_memory_peak=%s\n' "$(perf_redis_metric "$after" used_memory_peak)"
        printf 'maxmemory=%s\n' "$(perf_redis_metric "$after" maxmemory)"
    } >"$out"
}

perf_fetch_metrics() {
    local url=$1 out=$2
    if [ -z "$url" ]; then
        printf 'skipped\n' >"$out"
        return 0
    fi
    if ! curl -fsS "$url" >"$out" 2>/dev/null; then
        printf 'unavailable\n' >"$out"
    fi
}

perf_queue_metrics_summary() {
    local file=$1 out=$2 content
    if [ ! -s "$file" ]; then
        printf 'queue_metrics=unavailable\n' >"$out"
        return 0
    fi
    content=$(cat "$file")
    case "$content" in
        skipped|unavailable)
            printf 'queue_metrics=%s\n' "$content" >"$out"
            return 0
            ;;
    esac
    if ! grep -q '^miuno_queue_jobs' "$file"; then
        printf 'queue_metrics=absent\n' >"$out"
        return 0
    fi
    awk '
        /^miuno_queue_jobs/ {
            line = $0
            state = "unknown"
            if (match(line, /state="[^"]*"/)) {
                state = substr(line, RSTART + 7, RLENGTH - 8)
            }
            n = split(line, parts, " ")
            value = parts[n] + 0
            sums[state] += value
            total += value
        }
        END {
            printf "queue_jobs_total=%.0f\n", total
            for (s in sums) printf "queue_jobs_%s=%.0f\n", s, sums[s]
        }
    ' "$file" | sort >"$out"
}
