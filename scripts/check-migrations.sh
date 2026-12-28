#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# Release migrations are numbered SQL files. Published migrations are immutable
# and new ones append above every committed version. Migrations at or below the
# minimum supported version live in the installation snapshot instead.
set -eu
# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"
cd "$MIUNO_ROOT"

rel=${MIUNO_MIGRATIONS_DIR#"${MIUNO_ROOT}"/}
minimum_file="$rel/minimum_version"
if [[ ! -f "$minimum_file" ]]; then
    echo "check-migrations: missing $minimum_file" >&2
    exit 1
fi
floor_raw=$(tr -d '[:space:]' <"$minimum_file")
if [[ ! $floor_raw =~ ^[0-9]{4}$ ]]; then
    echo "check-migrations: invalid minimum supported version $floor_raw" >&2
    exit 1
fi
floor=$((10#$floor_raw))

shopt -s nullglob
files=("$rel"/*.sql)

max=0
while read -r path; do
    name=${path##*/}
    if [[ ! $name =~ ^([0-9]{4})_.+\.sql$ ]]; then
        echo "check-migrations: invalid published migration $path" >&2
        exit 1
    fi
    n=$((10#${BASH_REMATCH[1]}))
    if (( n > max )); then max=$n; fi
    if (( n > floor )); then
        git diff --exit-code HEAD -- "$path"
    elif [[ -e $path ]]; then
        git diff --exit-code HEAD -- "$path"
    fi
done < <(git ls-tree --name-only -r HEAD -- "$rel" | grep '\.sql$')

declare -A seen=()
for path in "${files[@]}"; do
    if [[ ! ${path##*/} =~ ^([0-9]{4})_.+\.sql$ ]]; then
        echo "check-migrations: expected NNNN_name.sql, got $path" >&2
        exit 1
    fi
    n=$((10#${BASH_REMATCH[1]}))
    if (( n == 0 )); then
        echo "check-migrations: duplicate or reserved version in $path" >&2
        exit 1
    fi
    if (( n <= floor )); then
        echo "check-migrations: $path is at or below the minimum supported version $floor and belongs in schema/snapshot.sql" >&2
        exit 1
    fi
    if [[ -n ${seen[$n]:-} ]]; then
        echo "check-migrations: duplicate or reserved version in $path" >&2
        exit 1
    fi
    seen[$n]=$path
    if (( n <= max )) && ! git cat-file -e "HEAD:$path" 2>/dev/null; then
        echo "check-migrations: $path must append above $max" >&2
        exit 1
    fi
done
printf 'check-migrations: %d release migrations above %s\n' "${#files[@]}" "$floor_raw"
