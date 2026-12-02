#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Holds the published migrations to an append-only chain.
#
# .DESCRIPTION
# The published set is the set in HEAD, not the set in the tree: a new file in
# the tree is a candidate and not yet published. A change to a file of HEAD, a
# removal, or a rename breaks the one chain from the base schema through every
# migration to the final schema. A new file has to carry a four digit number
# above every number already published, and no two new files may share one.
#
# The check compares the working tree with HEAD, so it runs before the commit
# that would publish a migration and is quiet on a clean tree.
#
# A chain that holds one number twice is not a chain: the migrator records the
# number alone, so the second file of the number is refused by the bookkeeping
# of the first. The check counts the numbers of the tree as well as the numbers
# of HEAD, and refuses a tree that holds one number twice - that is the check
# that would have caught the two files of 0040 that a merge brought together.
#
# The repair of such a chain is a renumbering: the file that was never in a
# release is given a number above every published one, and the file that is
# published stays where it is. The check allows that renumbering and only
# that: a file whose number is used twice in HEAD may be given another number,
# and the new number must be one that no file of the tree holds.
#
# .EXAMPLE
#   bash scripts/check-migrations.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

cd "$MIUNO_ROOT"
Rel=${MIUNO_MIGRATIONS_DIR#"$MIUNO_ROOT"/}

# The number of a migration, as the migrator reads it: the part of the name
# before the first underscore. A file without such a number is no migration.
number_of() {
    local name=${1##*/}
    if [[ $name =~ ^([0-9]{4})_ ]]; then
        printf '%s\n' "$((10#${BASH_REMATCH[1]}))"
        return 0
    fi
    return 1
}

# The paths of a number, as a space separated list.
declare -A PathsOfNumber=()

Published=$(git ls-tree -r --name-only HEAD -- "$Rel" | grep '\.sql$' || true)
Max=0
Count=0
for path in $Published; do
    Count=$((Count + 1))
    n=$(number_of "$path" || true)
    [ -n "$n" ] || continue
    if (( n > Max )); then Max=$n; fi
    PathsOfNumber[$n]="${PathsOfNumber[$n]:-}$path "
done

# The tree of the migrations, which holds the candidates as well as the
# published ones. Two files of one number in it are a chain that the migrator
# cannot walk, so the tree is counted before anything else is said about it.
declare -A TreeOfNumber=()
for path in "$MIUNO_MIGRATIONS_DIR"/*.sql; do
    [ -e "$path" ] || continue
    rel=${path#"$MIUNO_ROOT"/}
    n=$(number_of "$rel" || true)
    [ -n "$n" ] || continue
    TreeOfNumber[$n]="${TreeOfNumber[$n]:-}$rel "
done

Bad=0

for n in "${!TreeOfNumber[@]}"; do
    paths=${TreeOfNumber[$n]}
    count=0
    for path in $paths; do count=$((count + 1)); done
    if (( count > 1 )); then
        printf 'check-migrations: the number %04d is used by %d files of the tree:\n' "$((10#$n))" "$count" >&2
        for path in $paths; do
            printf '  %s\n' "${path#"$MIUNO_ROOT"/}" >&2
        done
        Bad=1
    fi
done

Changes=$(git diff --name-status HEAD -- "$Rel")
Added=""
while read -r status path rest; do
    [ -n "$status" ] || continue
    name=${path##*/}
    old=$(number_of "$path" || true)

    # Whether the number of this file is used by another file of HEAD. Such a
    # file was never part of a chain, so a renumbering of it is the repair of
    # the chain and not a break of one.
    Collides=0
    if [ -n "$old" ]; then
        count=0
        for p in ${PathsOfNumber[$old]:-}; do count=$((count + 1)); done
        if (( count > 1 )); then Collides=1; fi
    fi

    case "$status" in
        M*|T*)
            printf 'check-migrations: a published migration is changed: %s (%s)\n' "$name" "$status" >&2
            Bad=1
            ;;
        D*|R*|C*)
            if (( Collides == 0 )); then
                printf 'check-migrations: a published migration is removed or renamed: %s (%s)\n' "$name" "$status" >&2
                printf '  a published migration keeps its number; a chain is one chain\n' >&2
                Bad=1
                break
            fi
            # The name a renumbering takes has to be a candidate of its own: a
            # number above every published one, and one that no file of the
            # tree holds.
            if [ -n "$rest" ]; then
                rel=$rest
                new=$(number_of "$rest" || true)
                if [ -z "$new" ]; then
                    printf 'check-migrations: the new name of a migration has no NNNN_ name: %s\n' "$rest" >&2
                    Bad=1
                elif (( new <= Max )); then
                    printf 'check-migrations: %s does not append above %04d\n' "$rest" "$Max" >&2
                    Bad=1
                elif [ -n "${TreeOfNumber[$new]:-}" ] && [ "${TreeOfNumber[$new]}" != "$rel " ]; then
                    printf 'check-migrations: the number %04d is used by another file of the tree\n' "$((10#$new))" >&2
                    Bad=1
                fi
            fi
            ;;
        A*)
            if [[ ! $name =~ ^([0-9]{4})_[^/]+\.sql$ ]]; then
                printf 'check-migrations: a new migration has no NNNN_ name: %s\n' "$name" >&2
                Bad=1
                continue
            fi
            n=$((10#${BASH_REMATCH[1]}))
            if (( n <= Max )); then
                printf 'check-migrations: %s does not append above %04d\n' "$name" "$Max" >&2
                Bad=1
            fi
            if [[ " $Added " == *" $n "* ]]; then
                printf 'check-migrations: the number %04d is used twice\n' "$n" >&2
                Bad=1
            fi
            Added="$Added$n "
            ;;
    esac
done <<< "$Changes"

if [ "$Bad" -ne 0 ]; then
    exit 1
fi

printf 'check-migrations: %s published migrations, the tree only appends above %04d\n' "$Count" "$Max"
