#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Runs the ordered read or write matrix for one already-running service.
#
# .DESCRIPTION
# Each endpoint is measured at low, medium and high arrival rates. run-k6.sh
# performs one warm-up and three measured repetitions for every rate.
#
# Environment:
#   K6, READ_RATES, WRITE_RATES, READ_ENDPOINTS, WRITE_ENDPOINTS,
#   DURATION, WARMUP_DURATION, REPETITIONS
# Arguments:
#   SERVICE BASE_URL MANIFEST OUT_DIR [reads|writes|all]
set -eu

if [ "$#" -lt 4 ] || [ "$#" -gt 5 ]; then
    printf 'usage: %s SERVICE BASE_URL MANIFEST OUT_DIR [reads|writes|all]\n' "$0" >&2
    exit 2
fi

service=$1
base_url=$2
manifest=$3
out_dir=$4
mode=${5:-all}

repo=$(cd "$(dirname "$0")/../.." && pwd)
K6=${K6:-"$repo/.local/perf/bin/k6"}
DURATION=${DURATION:-20s}
WARMUP_DURATION=${WARMUP_DURATION:-8s}
REPETITIONS=${REPETITIONS:-3}
READ_RATES=${READ_RATES:-"10 50 100"}
WRITE_RATES=${WRITE_RATES:-"2 5 10"}
READ_ENDPOINTS=${READ_ENDPOINTS:-"notes/timeline notes/local-timeline users/notes users/show"}
WRITE_ENDPOINTS=${WRITE_ENDPOINTS:-"notes/create notes/reactions/create"}
reaction_block=0

if [ ! -x "$K6" ]; then
    printf 'k6 is not executable: %s\n' "$K6" >&2
    exit 2
fi
if [ ! -r "$manifest" ]; then
    printf 'manifest is not readable: %s\n' "$manifest" >&2
    exit 2
fi

run_rates() {
    endpoints=$1
    rates=$2
    for endpoint in $endpoints; do
        for rate in $rates; do
            reaction_base=0
            if [ "$endpoint" = "notes/reactions/create" ]; then
                reaction_base=$reaction_block
            fi
            if [ -n "${DATABASE_URL:-}" ] && [ -n "${STATS_DIR:-}" ]; then
                K6="$K6" BASE_URL="$base_url" MANIFEST="$manifest" OUT_DIR="$out_dir" \
                    WARMUP_DURATION="$WARMUP_DURATION" DATABASE_URL="$DATABASE_URL" STATS_DIR="$STATS_DIR" \
                    VALKEY_ADDR="${VALKEY_ADDR:-127.0.0.1:56379}" REACTION_BLOCK_BASE="$reaction_base" \
                    bash "$(dirname "$0")/run-with-stats.sh" "$service" "$endpoint" "$rate" "$REPETITIONS" "$DURATION"
            else
                K6="$K6" BASE_URL="$base_url" MANIFEST="$manifest" OUT_DIR="$out_dir" \
                    WARMUP_DURATION="$WARMUP_DURATION" REACTION_BLOCK_BASE="$reaction_base" \
                    bash "$(dirname "$0")/run-k6.sh" "$service" "$endpoint" "$rate" "$REPETITIONS" "$DURATION"
            fi
            if [ "$endpoint" = "notes/reactions/create" ]; then
                reaction_block=$((reaction_block + REPETITIONS + 1))
            fi
        done
    done
}

case "$mode" in
    reads)
        run_rates "$READ_ENDPOINTS" "$READ_RATES"
        ;;
    writes)
        run_rates "$WRITE_ENDPOINTS" "$WRITE_RATES"
        ;;
    all)
        run_rates "$READ_ENDPOINTS" "$READ_RATES"
        run_rates "$WRITE_ENDPOINTS" "$WRITE_RATES"
        ;;
    *)
        printf 'unknown mode: %s\n' "$mode" >&2
        exit 2
        ;;
esac

