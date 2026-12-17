#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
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
# Reaction scenarios notes:
#   notes/reactions/create  creates one reaction per iteration; run it only
#                           against a fresh dataset snapshot, as repeated
#                           creates for the same user and note are rejected.
#   notes/reactions/replace creates a reaction and replaces it with a second
#                           one in the same iteration, so it is repeatable.
#   notes/reactions/delete  creates a reaction and deletes it in the same
#                           iteration, so it is repeatable.
#
# Environment:
#   K6, BASE_URL, MANIFEST, OUT_DIR
#   DATABASE_URL (optional; records the meta switches in each run metadata)
#   TOKEN or TOKENS (optional; overrides the manifest token pool)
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

target_user_id=$(jq -r '.targetUserId // empty' "$MANIFEST")
tokens=${TOKENS:-$(jq -r '((.writerTokens // [.writerToken]) // []) | map(select(. != null)) | join(",")' "$MANIFEST")}
reaction_note_ids=${REACTION_NOTE_IDS:-$(jq -r '((.reactionNoteIds // .targetNoteIds // (if .targetNoteId then [.targetNoteId] else [] end)) // []) | join(",")' "$MANIFEST")}
deep_cursor_id=$(jq -r '.deepCursorId // .targetNoteIds[0] // .targetNoteId // empty' "$MANIFEST")
deep_cursor_ms=$(jq -r '.deepCursorMs // empty' "$MANIFEST")
deep_cursor_ms=${deep_cursor_ms:-0}
home_cursor_id=$(jq -r --arg fallback "$deep_cursor_id" '.homeCursorId // $fallback' "$MANIFEST")
home_cursor_ms=$(jq -r --argjson fallback "$deep_cursor_ms" '.homeCursorMs // $fallback' "$MANIFEST")
dataset_cursor_id=$(jq -r --arg fallback "$deep_cursor_id" '.datasetMidCursorId // $fallback' "$MANIFEST")
dataset_cursor_ms=$(jq -r --argjson fallback "$deep_cursor_ms" '.datasetMidCursorMs // $fallback' "$MANIFEST")
search_query=$(jq -r '.searchQuery // "performance"' "$MANIFEST")

guest=0
case "$endpoint" in
    *-guest) guest=1 ;;
esac

if [ "$guest" -eq 0 ] && [ -z "$tokens" ]; then
    printf 'the manifest has no writer token\n' >&2
    exit 2
fi
case "$endpoint" in
    notes/reactions/*)
        if [ -z "$reaction_note_ids" ] || [ "$reaction_note_ids" = "null" ]; then
            printf 'the manifest has no reaction note identifier\n' >&2
            exit 2
        fi
        ;;
esac

dataset_json=$(jq -c '{
    formatVersion,
    seed,
    baseTime,
    database,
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
}' "$MANIFEST")

meta_settings=null
if [ -n "${DATABASE_URL:-}" ]; then
    if captured=$(bash "$(dirname "$0")/capture-meta.sh" - "$DATABASE_URL" 2>/dev/null); then
        if [ -n "$captured" ]; then
            meta_settings=$captured
        fi
    fi
fi

token_count=$(jq -n --arg tokens "$tokens" '$tokens | split(",") | map(select(length > 0)) | length')
guest_json=false
if [ "$guest" -eq 1 ]; then
    guest_json=true
fi

mkdir -p "$OUT_DIR"
prefix="$OUT_DIR/${service}-${endpoint//\//_}-${rate}rps"

printf '%s\n' "warmup $service $endpoint rate=$rate duration=$warmup_duration guest=$guest"
BASE_URL=$BASE_URL TOKENS=$tokens SERVICE=$service ENDPOINT=$endpoint RATE=$rate DURATION=$warmup_duration \
    TARGET_USER_ID=$target_user_id REACTION_NOTE_IDS=$reaction_note_ids RUN_OFFSET=$reaction_block_base \
    DEEP_CURSOR_ID=$deep_cursor_id DEEP_CURSOR_MS=$deep_cursor_ms \
    HOME_CURSOR_ID=$home_cursor_id HOME_CURSOR_MS=$home_cursor_ms \
    DATASET_CURSOR_ID=$dataset_cursor_id DATASET_CURSOR_MS=$dataset_cursor_ms SEARCH_QUERY=$search_query \
    "$K6" run --quiet --summary-mode=disabled "$(dirname "$0")/k6-api.js" \
    >"$prefix-warmup.log" 2>&1

for repetition in $(seq 1 "$repetitions"); do
    printf '%s\n' "run $service $endpoint rate=$rate repetition=$repetition"
    started_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    BASE_URL=$BASE_URL TOKENS=$tokens SERVICE=$service ENDPOINT=$endpoint RATE=$rate DURATION=$duration \
        TARGET_USER_ID=$target_user_id REACTION_NOTE_IDS=$reaction_note_ids RUN_OFFSET=$((reaction_block_base + repetition)) \
        DEEP_CURSOR_ID=$deep_cursor_id DEEP_CURSOR_MS=$deep_cursor_ms \
        HOME_CURSOR_ID=$home_cursor_id HOME_CURSOR_MS=$home_cursor_ms \
        DATASET_CURSOR_ID=$dataset_cursor_id DATASET_CURSOR_MS=$dataset_cursor_ms SEARCH_QUERY=$search_query \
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
        --arg warmupDuration "$warmup_duration" \
        --arg startedAt "$started_at" \
        --argjson guest "$guest_json" \
        --argjson tokenCount "$token_count" \
        --argjson dataset "$dataset_json" \
        --argjson metaSettings "$meta_settings" \
        '{
            service: $service,
            endpoint: $endpoint,
            rate: $rate,
            repetition: $repetition,
            duration: $duration,
            warmupDuration: $warmupDuration,
            startedAt: $startedAt,
            auth: (if $guest then "guest" else "user" end),
            tokenCount: $tokenCount,
            dataset: $dataset,
            metaSettings: $metaSettings
        }' >"$prefix-run${repetition}.meta.json"
done
