#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Measures PostgreSQL and Redis work for a fixed number of sequential API requests.
#
# .DESCRIPTION
# The matrix runner measures sustained load and includes a warm-up. This
# script resets pg_stat_statements immediately before a small, fixed request
# window, so calls per request and database time per request are exact. It
# deliberately does not measure latency; use the k6 scripts for that.
#
# Scenarios cover the timeline family, cursor and filter variants, search,
# notes and reactions. Guest scenarios end in -guest and send no Authorization
# header. notes/reactions/create expects a fresh dataset snapshot;
# notes/reactions/replace and notes/reactions/delete cycle inside one
# iteration and can be repeated. The latter two emit two HTTP requests per
# iteration, so the request count is twice COUNT.
#
# Environment:
#   BASE_URL, MANIFEST, DATABASE_URL, COUNT, OUT_DIR
#   VALKEY_ADDR, VALKEY_DB (optional; captures commands only from that DB)
#   VALKEY_PASSWORD (optional; passed to valkey-cli through REDISCLI_AUTH)
#   VARS_URL (optional; expvar endpoint for Go heap and GC deltas)
#   TOKEN (optional; overrides the manifest token for redacted fixtures)
# Arguments:
#   SERVICE ENDPOINT
set -eu

if [ "$#" -ne 2 ]; then
    printf 'usage: %s SERVICE ENDPOINT\n' "$0" >&2
    exit 2
fi

service=$1
endpoint=$2
: "${BASE_URL:?BASE_URL is required}"
: "${MANIFEST:?MANIFEST is required}"
: "${DATABASE_URL:?DATABASE_URL is required}"
: "${OUT_DIR:?OUT_DIR is required}"

. "$(dirname "$0")/lib.sh"

count=${COUNT:-30}
if ! [[ "$count" =~ ^[1-9][0-9]*$ ]]; then
    printf 'COUNT must be a positive integer\n' >&2
    exit 2
fi

case "$endpoint" in
    notes/timeline|notes/timeline-deep|notes/timeline-since|notes/timeline-date|notes/timeline-files|\
    notes/local-timeline|notes/local-timeline-deep|notes/local-timeline-files|notes/local-timeline-guest|\
    notes/global-timeline|notes/global-timeline-deep|notes/global-timeline-files|notes/global-timeline-guest|\
    notes/hybrid-timeline|users/notes|users/notes-deep|users/notes-since|users/notes-files|users/notes-guest|\
    users/show|notes/search|notes/search-user|notes/search-until|notes/search-guest|\
    notes/create|notes/reactions/create|notes/reactions/replace|notes/reactions/delete)
        ;;
    *)
        printf 'unsupported endpoint: %s\n' "$endpoint" >&2
        exit 2
        ;;
esac

token=${TOKEN:-$(jq -r '.writerToken // .writerTokens[0] // empty' "$MANIFEST")}
target_user=$(jq -r '.targetUserId // empty' "$MANIFEST")
reaction_notes=${REACTION_NOTE_IDS:+$(printf '%s\n' "$REACTION_NOTE_IDS" | tr ',' '\n' | sed '/^$/d')}
if [ -z "${reaction_notes:-}" ]; then
    reaction_notes=$(jq -r '((.reactionNoteIds // .targetNoteIds // (if .targetNoteId then [.targetNoteId] else [] end)) // []) | .[]' "$MANIFEST")
fi
deep_cursor=$(jq -r '.deepCursorId // .targetNoteIds[0] // .targetNoteId // empty' "$MANIFEST")
deep_cursor_ms=$(jq -r '.deepCursorMs // empty' "$MANIFEST")
home_cursor=$(jq -r --arg fallback "$deep_cursor" '.homeCursorId // $fallback' "$MANIFEST")
home_cursor_ms=$(jq -r '.homeCursorMs // empty' "$MANIFEST")
if [ -z "$home_cursor_ms" ]; then
    home_cursor_ms=$deep_cursor_ms
fi
dataset_cursor=$(jq -r --arg fallback "$deep_cursor" '.datasetMidCursorId // $fallback' "$MANIFEST")
dataset_cursor_ms=$(jq -r '.datasetMidCursorMs // empty' "$MANIFEST")
if [ -z "$dataset_cursor_ms" ]; then
    dataset_cursor_ms=$deep_cursor_ms
fi
search_query=$(jq -r '.searchQuery // "performance"' "$MANIFEST")

guest=0
case "$endpoint" in
    *-guest) guest=1 ;;
esac
if [ "$guest" -eq 0 ] && [ -z "$token" ]; then
    printf 'the manifest has no writer token\n' >&2
    exit 2
fi

case "$endpoint" in
    notes/timeline-deep|notes/timeline-since)
        if [ -z "$home_cursor" ]; then
            printf 'the manifest has no home cursor identifier\n' >&2
            exit 2
        fi
        ;;
    notes/timeline-date)
        if [ -z "$home_cursor_ms" ]; then
            printf 'the manifest has no home cursor moment\n' >&2
            exit 2
        fi
        ;;
    users/notes-deep|users/notes-since)
        if [ -z "$deep_cursor" ]; then
            printf 'the manifest has no deep cursor identifier\n' >&2
            exit 2
        fi
        ;;
    notes/search-until|notes/local-timeline-deep|notes/global-timeline-deep)
        if [ -z "$dataset_cursor" ]; then
            printf 'the manifest has no dataset cursor identifier\n' >&2
            exit 2
        fi
        ;;
    users/notes|users/notes-deep|users/notes-since|users/notes-files|users/notes-guest|users/show|notes/search-user)
        if [ -z "$target_user" ]; then
            printf 'the manifest has no target user identifier\n' >&2
            exit 2
        fi
        ;;
esac

if [ "${endpoint#notes/reactions/}" != "$endpoint" ]; then
    if [ -z "$reaction_notes" ]; then
        reaction_total=0
    else
        reaction_total=$(printf '%s\n' "$reaction_notes" | awk 'NF { n++ } END { print n + 0 }')
    fi
    if [ "$reaction_total" -lt "$count" ]; then
        printf 'the manifest has fewer than %d reaction notes\n' "$count" >&2
        exit 2
    fi
fi

reaction_note_at() {
    printf '%s\n' "$reaction_notes" | sed -n "${1}p"
}

mkdir -p "$OUT_DIR"
prefix="$OUT_DIR/${service}-${endpoint//\//_}-fixed${count}"
status_file="$prefix.status"
: >"$status_file"

meta_output="$prefix.meta.json"
bash "$(dirname "$0")/capture-meta.sh" "$meta_output" "$DATABASE_URL"

wal_before="$prefix.wal-before.txt"
wal_after="$prefix.wal-after.txt"
perf_pg_wal_snapshot "$DATABASE_URL" >"$wal_before"
deadlocks_before=$(perf_pg_deadlocks "$DATABASE_URL")

redis_memory_before=
redis_memory_after=
if [ -n "${VALKEY_ADDR:-}" ]; then
    valkey_host=${VALKEY_ADDR%:*}
    valkey_port=${VALKEY_ADDR##*:}
    redis_memory_before="$prefix.redis-memory-before.txt"
    redis_memory_after="$prefix.redis-memory-after.txt"
    perf_valkey -h "$valkey_host" -p "$valkey_port" INFO memory >"$redis_memory_before"
fi

go_before="$prefix.go-vars-before.json"
go_after="$prefix.go-vars-after.json"
perf_fetch_json "${VARS_URL:-}" "$go_before"

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -qAtc 'SELECT pg_stat_statements_reset()' >/dev/null

valkey_pid=
if [ -n "${VALKEY_ADDR:-}" ] && [ -n "${VALKEY_DB:-}" ]; then
    valkey_host=${VALKEY_ADDR%:*}
    valkey_port=${VALKEY_ADDR##*:}
    perf_valkey -h "$valkey_host" -p "$valkey_port" monitor >"$prefix.redis-monitor.txt" 2>&1 &
    valkey_pid=$!
fi

run_request() {
    local path=$1 body=$2 code
    if [ "$guest" -eq 1 ]; then
        code=$(curl -sS -o /dev/null -w '%{http_code}' \
            -X POST -H 'Content-Type: application/json' \
            -d "$body" "$BASE_URL/api/$path" || true)
    else
        code=$(curl -sS -o /dev/null -w '%{http_code}' \
            -X POST -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
            -d "$body" "$BASE_URL/api/$path" || true)
    fi
    printf '%s\n' "$code" >>"$status_file"
}

for i in $(seq 1 "$count"); do
    case "$endpoint" in
        notes/timeline)
            run_request notes/timeline "$(jq -nc '{limit:20}')"
            ;;
        notes/timeline-deep)
            run_request notes/timeline "$(jq -nc --arg id "$home_cursor" '{limit:20,untilId:$id}')"
            ;;
        notes/timeline-since)
            run_request notes/timeline "$(jq -nc --arg id "$home_cursor" '{limit:20,sinceId:$id}')"
            ;;
        notes/timeline-date)
            run_request notes/timeline "$(jq -nc --argjson ms "$home_cursor_ms" '{limit:20,untilDate:$ms}')"
            ;;
        notes/timeline-files)
            run_request notes/timeline "$(jq -nc '{limit:20,withFiles:true}')"
            ;;
        notes/local-timeline|notes/local-timeline-guest)
            run_request notes/local-timeline "$(jq -nc '{limit:20}')"
            ;;
        notes/local-timeline-deep)
            run_request notes/local-timeline "$(jq -nc --arg id "$dataset_cursor" '{limit:20,untilId:$id}')"
            ;;
        notes/local-timeline-files)
            run_request notes/local-timeline "$(jq -nc '{limit:20,withFiles:true}')"
            ;;
        notes/global-timeline|notes/global-timeline-guest)
            run_request notes/global-timeline "$(jq -nc '{limit:20}')"
            ;;
        notes/global-timeline-deep)
            run_request notes/global-timeline "$(jq -nc --arg id "$dataset_cursor" '{limit:20,untilId:$id}')"
            ;;
        notes/global-timeline-files)
            run_request notes/global-timeline "$(jq -nc '{limit:20,withFiles:true}')"
            ;;
        notes/hybrid-timeline)
            run_request notes/hybrid-timeline "$(jq -nc '{limit:20}')"
            ;;
        users/notes|users/notes-guest)
            run_request users/notes "$(jq -nc --arg id "$target_user" '{userId:$id,limit:20}')"
            ;;
        users/notes-deep)
            run_request users/notes "$(jq -nc --arg id "$target_user" --arg until "$deep_cursor" '{userId:$id,limit:20,untilId:$until}')"
            ;;
        users/notes-since)
            run_request users/notes "$(jq -nc --arg id "$target_user" --arg since "$deep_cursor" '{userId:$id,limit:20,sinceId:$since}')"
            ;;
        users/notes-files)
            run_request users/notes "$(jq -nc --arg id "$target_user" '{userId:$id,limit:20,withFiles:true}')"
            ;;
        users/show)
            run_request users/show "$(jq -nc --arg id "$target_user" '{userId:$id}')"
            ;;
        notes/search|notes/search-guest)
            run_request notes/search "$(jq -nc --arg q "$search_query" '{query:$q,limit:20}')"
            ;;
        notes/search-user)
            run_request notes/search "$(jq -nc --arg q "$search_query" --arg id "$target_user" '{query:$q,userId:$id,limit:20}')"
            ;;
        notes/search-until)
            run_request notes/search "$(jq -nc --arg q "$search_query" --arg until "$dataset_cursor" '{query:$q,untilId:$until,limit:20}')"
            ;;
        notes/create)
            run_request notes/create "$(jq -nc --arg text "fixed performance note $i" '{text:$text,visibility:"public"}')"
            ;;
        notes/reactions/create)
            note=$(reaction_note_at "$i")
            run_request notes/reactions/create "$(jq -nc --arg id "$note" '{noteId:$id,reaction:"👍"}')"
            ;;
        notes/reactions/replace)
            note=$(reaction_note_at "$i")
            run_request notes/reactions/create "$(jq -nc --arg id "$note" '{noteId:$id,reaction:"❤"}')"
            run_request notes/reactions/create "$(jq -nc --arg id "$note" '{noteId:$id,reaction:"😆"}')"
            ;;
        notes/reactions/delete)
            note=$(reaction_note_at "$i")
            run_request notes/reactions/create "$(jq -nc --arg id "$note" '{noteId:$id,reaction:"🎉"}')"
            run_request notes/reactions/delete "$(jq -nc --arg id "$note" '{noteId:$id}')"
            ;;
    esac
done

if [ -n "$valkey_pid" ]; then
    kill -TERM "$valkey_pid" 2>/dev/null || true
    wait "$valkey_pid" 2>/dev/null || true
    awk -v db="[$VALKEY_DB " '
        index($0, db) {
            line = $0
            sub(/^.*\] "/, "", line)
            sub(/".*$/, "", line)
            counts[line]++
            total++
        }
        END {
            printf "commands=%d\n", total
            for (command in counts) printf "%s=%d\n", command, counts[command]
        }
    ' "$prefix.redis-monitor.txt" >"$prefix.redis-commands.txt"
fi

perf_pg_statements_summary "$DATABASE_URL" >"$prefix.pg-summary.txt"
perf_pg_statements_top "$DATABASE_URL" >"$prefix.pg-top.csv"

perf_pg_wal_snapshot "$DATABASE_URL" >"$wal_after"
perf_wal_summary "$wal_before" "$wal_after" "$prefix.wal.txt"
deadlocks_after=$(perf_pg_deadlocks "$DATABASE_URL")
{
    printf 'deadlocks_before=%s\n' "$deadlocks_before"
    printf 'deadlocks_after=%s\n' "$deadlocks_after"
    printf 'deadlocks_delta=%d\n' "$((deadlocks_after - deadlocks_before))"
    printf 'lock_wait_sampling=not_applicable_sequential\n'
} >"$prefix.locks.txt"

if [ -n "${VALKEY_ADDR:-}" ]; then
    valkey_host=${VALKEY_ADDR%:*}
    valkey_port=${VALKEY_ADDR##*:}
    perf_valkey -h "$valkey_host" -p "$valkey_port" INFO memory >"$redis_memory_after"
    perf_redis_memory_summary "$redis_memory_before" "$redis_memory_after" "$prefix.redis-summary.txt"
fi

perf_fetch_json "${VARS_URL:-}" "$go_after"
perf_go_runtime_summary "$go_before" "$go_after" "$prefix.go-runtime.json"

awk 'BEGIN{calls=0; non2xx=0} {calls++; if ($0 !~ /^2[0-9][0-9]$/) non2xx++} END{printf "requests=%d non2xx=%d\n", calls, non2xx}' "$status_file" >"$prefix.requests.txt"
printf 'wrote %s and %s\n' "$prefix.pg-summary.txt" "$prefix.pg-top.csv"
