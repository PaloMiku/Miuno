#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Checks that the generated files still carry their marker and their generator.
#
# .DESCRIPTION
# The files that are output of a tool must never be edited by hand. The
# header of each one says so (the SQL schema carries SPDX lines first). A
# change to one of them without a change to the tools that write it is
# either a hand edit or a stale table; both are refused.
#
# Every generated file has its own generators, and the check asks the
# question once for each of them: did this file change while none of the
# files its own generators read changed? A file that is the output of
# another generator is not an excuse for a hand edit of this one, and a
# generator of another file is not a generator of this one.
#
# A deliberate refresh of a frozen table regenerates it without changing its
# tool. MIUNO_ALLOW_GENERATED=1 lifts the second half of the check for that one
# case; the markers are still checked.
#
# .EXAMPLE
#   bash scripts/check-generated.sh
#   MIUNO_ALLOW_GENERATED=1 bash scripts/check-generated.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

cd "$MIUNO_ROOT"
rel() { printf '%s\n' "${1#"$MIUNO_ROOT"/}"; }

# The generated files, and the files their own generators read.
#
# The Makefile is an input of every one of them: it carries the version of
# the compiler of the queries and the version of the linter, and a change
# of it changes what the tools write.
declare -A Generators

Generators["$MIUNO_GENERATED_SCHEMA"]="$MIUNO_TOOLS_DIR"
Generators["$MIUNO_GENERATED_SCHEMA_FINAL"]="$MIUNO_TOOLS_DIR $MIUNO_MIGRATIONS_DIR $MIUNO_GENERATED_SCHEMA"
Generators["$MIUNO_SQLC_YAML"]="$MIUNO_TOOLS_DIR $MIUNO_GENERATED_SCHEMA_FINAL $MIUNO_SQLC_DIR"
Generators["$MIUNO_GENERATED_SQLC/models.go"]="$MIUNO_SQLC_DIR $MIUNO_SQLC_YAML"
Generators["$MIUNO_GENERATED_SQLC/db.go"]="$MIUNO_SQLC_DIR $MIUNO_SQLC_YAML"
Generators["$MIUNO_GENERATED_SQLC/querier.go"]="$MIUNO_SQLC_DIR $MIUNO_SQLC_YAML"
Generators["$MIUNO_SQLC_DIR/chart-claims.sql"]="$MIUNO_TOOLS_DIR/chartqueries $MIUNO_BACKEND_DIR/internal/core/chart/definitions.go"
Generators["$MIUNO_BACKEND_DIR/internal/core/chart/claims_generated.go"]="$MIUNO_TOOLS_DIR/chartqueries $MIUNO_BACKEND_DIR/internal/core/chart/definitions.go"
Generators["$MIUNO_SQLC_DIR/federatedinstance-list.sql"]="$MIUNO_TOOLS_DIR/instancequeries"

Generated=(
    "$MIUNO_GENERATED_SCHEMA"
    "$MIUNO_GENERATED_SCHEMA_FINAL"
    "$MIUNO_SQLC_YAML"
    "$MIUNO_GENERATED_SQLC/models.go"
    "$MIUNO_GENERATED_SQLC/db.go"
    "$MIUNO_GENERATED_SQLC/querier.go"
    "$MIUNO_SQLC_DIR/chart-claims.sql"
    "$MIUNO_BACKEND_DIR/internal/core/chart/claims_generated.go"
    "$MIUNO_SQLC_DIR/federatedinstance-list.sql"
)

# The compiler of the queries writes one file per domain of the port, and
# the names of those files are not written down anywhere: the glob finds
# them, and a glob that finds nothing is no file at all.
for file in "$MIUNO_GENERATED_SQLC"/*.sql.go; do
    [ -e "$file" ] || continue
    Generated+=("$file")
    Generators["$file"]="$MIUNO_SQLC_DIR $MIUNO_SQLC_YAML"
done

Bad=0
for file in "${Generated[@]}"; do
    if [ ! -f "$file" ]; then
        printf 'check-generated: %s is missing\n' "$file" >&2
        Bad=1
        continue
    fi
    Marked=0
    Lines=0
    while IFS= read -r line && (( Lines < 8 )); do
        Lines=$((Lines + 1))
        case "$line" in
            *"DO NOT EDIT"*|*"do not edit by hand"*) Marked=1 ;;
        esac
    done < "$file"
    if [ "$Marked" -eq 0 ]; then
        printf 'check-generated: %s lost its generated marker\n' "$file" >&2
        Bad=1
    fi

    if [ -n "${MIUNO_ALLOW_GENERATED:-}" ]; then
        continue
    fi

    # The status of the tree and not the difference against the last
    # commit: a generator that is a new file and is not added to the tree
    # yet is a change of the tree as well.
    Changed=$(git status --porcelain -- "$(rel "$file")")
    if [ -z "$Changed" ]; then
        continue
    fi

    Paths=()
    Names=()
    for input in ${Generators[$file]} "$MIUNO_BACKEND_MAKEFILE"; do
        Paths+=("$(rel "$input")")
        Names+=("$(rel "$input")")
    done
    ToolDiff=$(git status --porcelain -- "${Paths[@]}")
    if [ -z "$ToolDiff" ]; then
        printf 'check-generated: %s changed and none of its generators changed:\n' "$(rel "$file")" >&2
        printf '  its generators are %s\n' "${Names[*]}" >&2
        printf '  regenerate it from its generators, or set MIUNO_ALLOW_GENERATED=1 for a deliberate refresh\n' >&2
        Bad=1
    fi
done

if [ "$Bad" -ne 0 ]; then
    exit 1
fi

printf 'check-generated: %d generated files carry their markers and match their generators\n' "${#Generated[@]}"
