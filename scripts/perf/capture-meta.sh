#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Captures the performance-related switches of the instance meta row.
#
# .DESCRIPTION
# The configuration values are recorded separately from what the running
# process actually reads. FTT settings have no runtime reader in this tree,
# while enableReactionsBuffering is applied at startup and by update-meta.
# The output carries no credentials.
#
# Usage:
#   capture-meta.sh OUT_JSON DATABASE_URL
#   OUT_JSON may be - to write the JSON document to stdout.
set -eu

if [ "$#" -ne 2 ]; then
    printf 'usage: %s OUT_JSON DATABASE_URL\n' "$0" >&2
    exit 2
fi

out=$1
database_url=$2

meta=$(psql "$database_url" -v ON_ERROR_STOP=1 -qAtc "
    SELECT json_build_object(
        'enableFanoutTimeline', \"enableFanoutTimeline\",
        'enableFanoutTimelineDbFallback', \"enableFanoutTimelineDbFallback\",
        'perLocalUserUserTimelineCacheMax', \"perLocalUserUserTimelineCacheMax\",
        'perRemoteUserUserTimelineCacheMax', \"perRemoteUserUserTimelineCacheMax\",
        'perUserHomeTimelineCacheMax', \"perUserHomeTimelineCacheMax\",
        'perUserListTimelineCacheMax', \"perUserListTimelineCacheMax\",
        'enableReactionsBuffering', \"enableReactionsBuffering\",
        'ugcVisibilityForVisitor', \"ugcVisibilityForVisitor\",
        'canSearchNotesSetting', policies->>'canSearchNotes'
    )
    FROM meta
    ORDER BY id DESC
    LIMIT 1
")
if [ -z "$meta" ]; then
    meta=null
fi

document=$(jq -n --arg capturedAt "$(date -u +%Y-%m-%dT%H:%M:%SZ)" --argjson meta "$meta" '{
    capturedAt: $capturedAt,
    source: "meta (latest row)",
    meta: $meta
}')

if [ "$out" = "-" ]; then
    printf '%s\n' "$document"
else
    mkdir -p "$(dirname "$out")"
    printf '%s\n' "$document" >"$out"
fi
