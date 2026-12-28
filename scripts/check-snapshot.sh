#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# The installation snapshot must cover the newest release migration and record
# the minimum supported version, so a fresh install starts at or above the
# oldest database the migrator accepts.
set -eu
# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"
cd "$MIUNO_ROOT"

rel=${MIUNO_MIGRATIONS_DIR#"${MIUNO_ROOT}"/}
minimum_file="$rel/minimum_version"
if [[ ! -f "$minimum_file" ]]; then
    echo "check-snapshot: missing $minimum_file" >&2
    exit 1
fi
floor_raw=$(tr -d '[:space:]' <"$minimum_file")
if [[ ! $floor_raw =~ ^[0-9]{4}$ ]]; then
    echo "check-snapshot: invalid minimum supported version $floor_raw" >&2
    exit 1
fi
floor=$((10#${floor_raw}))

latest=0
shopt -s nullglob
for path in "$rel"/*.sql; do
    name=${path##*/}
    if [[ $name =~ ^([0-9]{4})_.+\.sql$ ]]; then
        n=$((10#${BASH_REMATCH[1]}))
        if (( n > latest )); then latest=$n; fi
    fi
done

snapshot_max=0
snapshot_floor=0
snapshot_records=0
while read -r version; do
    snapshot_records=$((snapshot_records + 1))
    n=$((10#$version))
    if (( n > snapshot_max )); then snapshot_max=$n; fi
    if (( n == floor )); then snapshot_floor=1; fi
done < <(sed -nE "s/^INSERT INTO public\.misskey_go_migrations \(version, name\) VALUES \('([0-9]{4})[^']*'.*/\1/p" "$MIUNO_SNAPSHOT")

if (( snapshot_records == 0 )); then
    echo "check-snapshot: schema/snapshot.sql has no migration records" >&2
    exit 1
fi
if (( snapshot_floor == 0 )); then
    echo "check-snapshot: schema/snapshot.sql does not record the minimum supported version $floor_raw" >&2
    exit 1
fi
if (( snapshot_max < latest )); then
    printf 'check-snapshot: schema/snapshot.sql covers migrations through %04d, but the newest migration is %04d\n' "$snapshot_max" "$latest" >&2
    printf 'check-snapshot: refresh it with: go run ./tools/schemadump -dsn "$MIUNO_TEST_DATABASE" -database-name miuno_schema_final -snapshot\n' >&2
    exit 1
fi
printf 'check-snapshot: snapshot covers migrations through %04d (newest %04d)\n' "$snapshot_max" "$latest"
