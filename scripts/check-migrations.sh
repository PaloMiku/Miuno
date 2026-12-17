#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# Before the first release only the installation baseline may change.
# The first release pins its digest. Later releases append numbered SQL.
set -eu
# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"
cd "$MIUNO_ROOT"

rel=${MIUNO_MIGRATIONS_DIR#"$MIUNO_ROOT"/}
lock=${MIUNO_BASE_SCHEMA#"$MIUNO_ROOT"/}.sha256
shopt -s nullglob
files=("$rel"/*.sql)

if ! git cat-file -e "HEAD:$lock" 2>/dev/null; then
    if (( ${#files[@]} )); then
        echo "check-migrations: edit schema/schema.sql until the first release freezes it" >&2
        exit 1
    fi
    if [[ -f $lock ]]; then
        sha256sum -c "$lock"
    fi
    echo "check-migrations: single pre-release baseline"
    exit 0
fi

git diff --exit-code HEAD -- "$lock" "$MIUNO_BASE_SCHEMA"
sha256sum -c "$lock"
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
printf 'check-migrations: frozen baseline and %d release migrations\n' "${#files[@]}"
