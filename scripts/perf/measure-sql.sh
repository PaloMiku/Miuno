#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Measures PostgreSQL work for a fixed number of sequential API requests.
#
# .DESCRIPTION
# The matrix runner measures sustained load and includes a warm-up. This
# script resets pg_stat_statements immediately before a small, fixed request
# window, so calls per request and database time per request are exact. It
# deliberately does not measure latency; use the k6 scripts for that.
#
# Environment:
#   BASE_URL, MANIFEST, DATABASE_URL, COUNT, OUT_DIR
#   VALKEY_ADDR, VALKEY_DB (optional; captures commands only from that DB)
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

count=${COUNT:-30}
if ! [[ "$count" =~ ^[1-9][0-9]*$ ]]; then
    printf 'COUNT must be a positive integer\n' >&2
    exit 2
fi

token=$(jq -r '.writerToken // .writerTokens[0] // empty' "$MANIFEST")
target_user=$(jq -r '.targetUserId // empty' "$MANIFEST")
reaction_notes=$(jq -r '(.reactionNoteIds // .targetNoteIds // [.targetNoteId] | .[]) // empty' "$MANIFEST")
if [ -z "$token" ]; then
    printf 'the manifest has no writer token\n' >&2
    exit 2
fi

mkdir -p "$OUT_DIR"
prefix="$OUT_DIR/${service}-${endpoint//\//_}-fixed${count}"
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -qAtc 'SELECT pg_stat_statements_reset()' >/dev/null

status_file="$prefix.status"
: >"$status_file"
valkey_pid=
if [ -n "${VALKEY_ADDR:-}" ] && [ -n "${VALKEY_DB:-}" ]; then
    valkey_host=${VALKEY_ADDR%:*}
    valkey_port=${VALKEY_ADDR##*:}
    valkey-cli -h "$valkey_host" -p "$valkey_port" monitor >"$prefix.redis-monitor.txt" 2>&1 &
    valkey_pid=$!
fi
for i in $(seq 1 "$count"); do
    case "$endpoint" in
        notes/timeline|notes/local-timeline)
            body=$(jq -nc '{limit:20}')
            ;;
        users/notes)
            body=$(jq -nc --arg id "$target_user" '{userId:$id,limit:20}')
            ;;
        users/show)
            body=$(jq -nc --arg id "$target_user" '{userId:$id}')
            ;;
        notes/create)
            body=$(jq -nc --arg text "fixed performance note $i" '{text:$text,visibility:"public"}')
            ;;
        notes/reactions/create)
            note=$(printf '%s\n' "$reaction_notes" | sed -n "${i}p")
            if [ -z "$note" ]; then
                printf 'the manifest has fewer than %d reaction notes\n' "$count" >&2
                exit 2
            fi
            body=$(jq -nc --arg id "$note" '{noteId:$id,reaction:"👍"}')
            ;;
        *)
            printf 'unsupported endpoint: %s\n' "$endpoint" >&2
            exit 2
            ;;
    esac
    code=$(curl -sS -o /dev/null -w '%{http_code}' \
        -X POST -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
        -d "$body" "$BASE_URL/api/$endpoint" || true)
    printf '%s\n' "$code" >>"$status_file"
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

awk 'BEGIN{calls=0; non2xx=0} {calls++; if ($0 !~ /^2[0-9][0-9]$/) non2xx++} END{printf "requests=%d non2xx=%d\n", calls, non2xx}' "$status_file" >"$prefix.requests.txt"
printf 'wrote %s and %s\n' "$prefix.pg-summary.txt" "$prefix.pg-top.csv"
