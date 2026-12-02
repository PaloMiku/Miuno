#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Runs one warm-up and three measured repetitions of one API scenario.
#
# .DESCRIPTION
# The script is intentionally small: the benchmark matrix, environment
# capture and analysis live outside the load generator so that no measurement
# depends on the harness doing work while k6 runs.
#
# Environment:
#   K6, BASE_URL, MANIFEST, OUT_DIR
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
repetitions=$4
duration=$5
warmup_duration=${WARMUP_DURATION:-10s}
reaction_block_base=${REACTION_BLOCK_BASE:-0}

: "${K6:?K6 is required}"
: "${BASE_URL:?BASE_URL is required}"
: "${MANIFEST:?MANIFEST is required}"
: "${OUT_DIR:?OUT_DIR is required}"

target_user_id=$(jq -r '.targetUserId' "$MANIFEST")
tokens=$(jq -r '(.writerTokens // [.writerToken]) | join(",")' "$MANIFEST")
reaction_note_ids=$(jq -r '(.reactionNoteIds // .targetNoteIds // [.targetNoteId]) | join(",")' "$MANIFEST")

if [ -z "$tokens" ] || [ "$tokens" = "null" ]; then
    printf 'the manifest has no writer token\n' >&2
    exit 2
fi
if [ -z "$reaction_note_ids" ] || [ "$reaction_note_ids" = "null" ]; then
    printf 'the manifest has no reaction note identifier\n' >&2
    exit 2
fi

mkdir -p "$OUT_DIR"
prefix="$OUT_DIR/${service}-${endpoint//\//_}-${rate}rps"

printf '%s\n' "warmup $service $endpoint rate=$rate duration=$warmup_duration"
BASE_URL=$BASE_URL TOKENS=$tokens SERVICE=$service ENDPOINT=$endpoint RATE=$rate DURATION=$warmup_duration \
    TARGET_USER_ID=$target_user_id REACTION_NOTE_IDS=$reaction_note_ids RUN_OFFSET=$reaction_block_base \
    "$K6" run --quiet --summary-mode=disabled "$(dirname "$0")/k6-api.js" \
    >"$prefix-warmup.log" 2>&1

for repetition in $(seq 1 "$repetitions"); do
    printf '%s\n' "run $service $endpoint rate=$rate repetition=$repetition"
    started_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    BASE_URL=$BASE_URL TOKENS=$tokens SERVICE=$service ENDPOINT=$endpoint RATE=$rate DURATION=$duration \
        TARGET_USER_ID=$target_user_id REACTION_NOTE_IDS=$reaction_note_ids RUN_OFFSET=$((reaction_block_base + repetition)) \
        "$K6" run --quiet \
        --summary-export "$prefix-run${repetition}.summary.json" \
        "$(dirname "$0")/k6-api.js" \
        >"$prefix-run${repetition}.log" 2>&1
    jq -n \
        --arg service "$service" \
        --arg endpoint "$endpoint" \
        --argjson rate "$rate" \
        --argjson repetition "$repetition" \
        --arg duration "$duration" \
        --arg startedAt "$started_at" \
        '{service:$service, endpoint:$endpoint, rate:$rate, repetition:$repetition, duration:$duration, startedAt:$startedAt}' \
        >"$prefix-run${repetition}.meta.json"
done
