#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Runs the ordered read or write matrix for one already-running service.
#
# .DESCRIPTION
# Each endpoint is measured at low, medium and high arrival rates. run-k6.sh
# performs one warm-up and three measured repetitions for every rate.
# Reaction endpoints advance the reaction note window for every rate and
# repetition so a successful create is not rejected as a duplicate; a fresh
# dataset snapshot is still required before repeating the whole write matrix
# (see notes/reactions/create in run-k6.sh).
#
# Environment:
#   K6, READ_RATES, WRITE_RATES, READ_ENDPOINTS, WRITE_ENDPOINTS,
#   DURATION, WARMUP_DURATION, REPETITIONS
#   DATABASE_URL, STATS_DIR (optional; enables run-with-stats.sh capture)
#   VALKEY_ADDR, VALKEY_PASSWORD, VARS_URL, METRICS_URL (optional metrics)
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
# notes/search, notes/search-user and notes/search-guest are left out of the
# default set: note search is disabled under the default policy and the endpoint
# answers 400 UNAVAILABLE. Add them to READ_ENDPOINTS after enabling search.
READ_ENDPOINTS=${READ_ENDPOINTS:-"notes/timeline notes/timeline-deep notes/timeline-since notes/timeline-files notes/local-timeline notes/global-timeline notes/hybrid-timeline users/notes users/notes-deep users/notes-files users/show"}
WRITE_ENDPOINTS=${WRITE_ENDPOINTS:-"notes/create notes/reactions/create notes/reactions/replace notes/reactions/delete"}
reaction_block=0

if [ ! -x "$K6" ]; then
    printf 'k6 is not executable: %s\n' "$K6" >&2
    exit 2
fi
if [ ! -r "$manifest" ]; then
    printf 'manifest is not readable: %s\n' "$manifest" >&2
    exit 2
fi

mkdir -p "$out_dir"
bash "$(dirname "$0")/capture-environment.sh" "$out_dir/environment.json" || true
meta_settings=null
if [ -n "${DATABASE_URL:-}" ]; then
    if captured=$(bash "$(dirname "$0")/capture-meta.sh" - "$DATABASE_URL" 2>/dev/null); then
        if [ -n "$captured" ]; then
            meta_settings=$captured
        fi
    fi
fi
dataset_json=$(jq -c '{
    formatVersion,
    seed,
    baseTime,
    preset,
    users,
    localUsers,
    remoteUsers,
    totalAccounts,
    follows,
    followsPerUser,
    notes,
    notesPerUser,
    reactions,
    followerMin,
    followerMax,
    followerMean,
    followerP50,
    followerP90,
    followerP99,
    hotUserId,
    hotUsername,
    hotUserFollowers,
    hotUserShare,
    targetUserId,
    deepCursorId,
    deepCursorMs,
    homeCursorId,
    homeCursorMs,
    datasetMidCursorId,
    datasetMidCursorMs,
    searchQuery
}' "$manifest")
jq -n \
    --arg capturedAt "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    --arg mode "$mode" \
    --arg readEndpoints "$READ_ENDPOINTS" \
    --arg writeEndpoints "$WRITE_ENDPOINTS" \
    --arg readRates "$READ_RATES" \
    --arg writeRates "$WRITE_RATES" \
    --argjson repetitions "$REPETITIONS" \
    --arg duration "$DURATION" \
    --arg warmupDuration "$WARMUP_DURATION" \
    --arg k6 "$K6" \
    --argjson dataset "$dataset_json" \
    --argjson metaSettings "$meta_settings" \
    '{
        capturedAt: $capturedAt,
        mode: $mode,
        readEndpoints: ($readEndpoints | split(" ") | map(select(length > 0))),
        writeEndpoints: ($writeEndpoints | split(" ") | map(select(length > 0))),
        readRatesRps: ($readRates | split(" ") | map(select(length > 0) | tonumber)),
        writeRatesRps: ($writeRates | split(" ") | map(select(length > 0) | tonumber)),
        repetitions: $repetitions,
        duration: $duration,
        warmupDuration: $warmupDuration,
        k6: $k6,
        dataset: $dataset,
        metaSettings: $metaSettings
    }' >"$out_dir/matrix-meta.json"

run_rates() {
    endpoints=$1
    rates=$2
    for endpoint in $endpoints; do
        for rate in $rates; do
            reaction_base=0
            case "$endpoint" in
                notes/reactions/*) reaction_base=$reaction_block ;;
            esac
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
            case "$endpoint" in
                notes/reactions/*) reaction_block=$((reaction_block + REPETITIONS + 1)) ;;
            esac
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
