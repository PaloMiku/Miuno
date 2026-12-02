#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Flattens the k6 summary files of a run directory into CSV.
#
# .DESCRIPTION
# The raw summary JSON and meta JSON stay the source of truth. This command
# only makes the measured repetitions easy to inspect and compare. A missing
# dropped_iterations metric means k6 did not drop an iteration, so it is 0.
#
# Usage:
#   summarize.sh OUT_CSV RUN_DIR
set -eu

if [ "$#" -ne 2 ]; then
    printf 'usage: %s OUT_CSV RUN_DIR\n' "$0" >&2
    exit 2
fi

out=$1
dir=$2
printf '%s\n' 'service,endpoint,rate_rps,repetition,started_at,duration,requests,achieved_rps,avg_ms,p50_ms,p90_ms,p95_ms,p99_ms,error_pct,timeout_pct,dropped_iterations' >"$out"

found=0
while IFS= read -r summary; do
    found=1
    meta=${summary%.summary.json}.meta.json
    if [ ! -r "$meta" ]; then
        printf 'missing metadata: %s\n' "$meta" >&2
        exit 1
    fi
    jq -r --slurpfile meta "$meta" '
        ($meta[0]) as $m |
        [
            $m.service,
            $m.endpoint,
            $m.rate,
            $m.repetition,
            $m.startedAt,
            $m.duration,
            (.metrics.http_reqs.count // 0),
            (.metrics.http_reqs.rate // 0),
            (.metrics.http_req_duration.avg // 0),
            (.metrics.http_req_duration.med // 0),
            (.metrics.http_req_duration["p(90)"] // 0),
            (.metrics.http_req_duration["p(95)"] // 0),
            (.metrics.http_req_duration["p(99)"] // 0),
            ((.metrics.http_req_failed.value // 0) * 100),
            ((.metrics.timeout_requests.value // 0) * 100),
            (.metrics.dropped_iterations.count // .metrics.dropped_iterations.value // 0)
        ] | @csv
    ' "$summary" >>"$out"
done < <(find "$dir" -maxdepth 1 -type f -name '*-run*.summary.json' | sort)

if [ "$found" -eq 0 ]; then
    printf 'no summary files under %s\n' "$dir" >&2
    exit 1
fi

