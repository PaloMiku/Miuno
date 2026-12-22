#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# Release migrations are numbered SQL files. Published migrations are immutable
# and new ones append above every committed version.
set -eu
# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"
cd "$MIUNO_ROOT"

rel=${MIUNO_MIGRATIONS_DIR#"$MIUNO_ROOT"/}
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
    git diff --exit-code HEAD -- "$path"
done < <(git ls-tree --name-only -r HEAD -- "$rel" | grep '\.sql$')

declare -A seen=()
for path in "${files[@]}"; do
    if [[ ! ${path##*/} =~ ^([0-9]{4})_.+\.sql$ ]]; then
        echo "check-migrations: expected NNNN_name.sql, got $path" >&2
        exit 1
    fi
    n=$((10#${BASH_REMATCH[1]}))
    if [[ -n ${seen[$n]:-} ]] || (( n == 0 )); then
        echo "check-migrations: duplicate or reserved version in $path" >&2
        exit 1
    fi
    seen[$n]=$path
    if (( n <= max )) && ! git cat-file -e "HEAD:$path" 2>/dev/null; then
        echo "check-migrations: $path must append above $max" >&2
        exit 1
    fi
done
printf 'check-migrations: %d release migrations\n' "${#files[@]}"
