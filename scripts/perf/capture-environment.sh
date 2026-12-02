#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Writes the versions and host facts that a performance comparison needs.
#
# .DESCRIPTION
# Every command is best-effort: a missing optional tool is recorded as null
# rather than making the baseline fail. The output holds no credentials.
#
# Usage:
#   capture-environment.sh OUT_JSON
set -eu

if [ "$#" -ne 1 ]; then
    printf 'usage: %s OUT_JSON\n' "$0" >&2
    exit 2
fi

out=$1
value() {
    "$@" 2>/dev/null | head -n 1 || true
}

repo=$(cd "$(dirname "$0")/../.." && pwd)
go_version=$(value go version)
node_version=$(value node --version)
pnpm_version=$(value pnpm --version)
psql_version=$(value psql --version)
valkey_version=$(value valkey-cli --version)
redis_version=$(value redis-cli --version)
k6_version=$(value "${K6:-$repo/.local/perf/bin/k6}" version)
openssl_version=$(value openssl version)
kernel=$(value uname -srm)
cpu=$(lscpu 2>/dev/null | sed -n 's/^Model name:[[:space:]]*//p' | head -n 1 || true)
cores=$(value nproc)
memory_bytes=$(value awk '/MemTotal/ {print $2 * 1024}' /proc/meminfo)
head=$(value git -C "$repo" rev-parse HEAD)
upstream=$(value sed -n 's/^UPSTREAM_COMMIT ?= //p' "$repo/Makefile")

jq -n \
    --arg capturedAt "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    --arg gitHead "$head" \
    --arg upstreamCommit "$upstream" \
    --arg go "$go_version" \
    --arg node "$node_version" \
    --arg pnpm "$pnpm_version" \
    --arg psql "$psql_version" \
    --arg valkey "$valkey_version" \
    --arg redis "$redis_version" \
    --arg k6 "$k6_version" \
    --arg openssl "$openssl_version" \
    --arg kernel "$kernel" \
    --arg cpu "$cpu" \
    --argjson cores "${cores:-null}" \
    --argjson memoryBytes "${memory_bytes:-null}" \
    '{
        capturedAt: $capturedAt,
        gitHead: $gitHead,
        upstreamCommit: $upstreamCommit,
        versions: {
            go: $go,
            node: $node,
            pnpm: $pnpm,
            postgresql: $psql,
            valkey: $valkey,
            redisCli: $redis,
            k6: $k6,
            openssl: $openssl
        },
        host: {
            kernel: $kernel,
            cpu: $cpu,
            logicalCores: $cores,
            memoryBytes: $memoryBytes
        }
    }' >"$out"
