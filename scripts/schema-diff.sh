#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
# Compare the installed schema to the desired schema in a private PostgreSQL 18 cluster.
set -euo pipefail
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"
cd "$MIUNO_ROOT"

delta="$MIUNO_TOOLS_DIR/pgdelta/node_modules/.bin/pgdelta"
if [[ ! -x $delta ]]; then
    echo 'Run npm ci --prefix tools/pgdelta --ignore-scripts first.' >&2
    exit 1
fi
[[ $(initdb --version) == *" 18."* ]] || { echo 'PostgreSQL 18 is required.' >&2; exit 1; }

work=$(mktemp -d /tmp/miuno-diff.XXXXXXXX)
cleanup() {
    if [[ -f $work/data/postmaster.pid ]]; then
        pg_ctl -D "$work/data" -m fast -w stop >/dev/null || return
    fi
    rm -r -- "$work"
}
trap cleanup EXIT
unset PGSERVICE PGHOSTADDR PGDATABASE PGPASSWORD PGOPTIONS
export PGHOST="$work" PGPORT=5432 PGUSER=miuno
initdb -D "$work/data" -U "$PGUSER" --auth-local=trust --auth-host=reject --locale=C -E UTF8 >/dev/null
pg_ctl -D "$work/data" -o "-k $work -h '' -p $PGPORT" -l "$work/postgres.log" -w start >/dev/null

go run ./tools/schemadump -dsn "host=$work port=$PGPORT user=$PGUSER dbname=miuno_schema_final" -out "$work/replay.sql"
createdb current_schema_db
createdb desired_schema_db
psql -Xq -v ON_ERROR_STOP=1 -d current_schema_db -f "$work/replay.sql" >/dev/null
psql -Xq -v ON_ERROR_STOP=1 -d desired_schema_db -f internal/db/migration_sql/create.sql -f schema/desired.sql

mkdir -p scratch
out=$(mktemp -d "$MIUNO_ROOT/scratch/pgdelta.XXXXXXXX")
echo "Review directory: $out"
"$delta" plan --profile raw --renames off --strict-coverage \
    --source "postgresql:///current_schema_db?host=$work" \
    --desired "postgresql:///desired_schema_db?host=$work" --out "$out/plan.json"

node - "$out/plan.json" <<'JS'
const { safetyReport, filteredDeltas } = require(process.argv[2]);
if (safetyReport.nonTransactionalActions !== 0 || safetyReport.destructiveActions !== 0 || filteredDeltas.length) {
    console.error('Manual SQL required. Review filtered, destructive or non-transactional actions in plan.json.');
    process.exit(1);
}
JS
"$delta" render --plan "$out/plan.json" --out "$out/draft.sql" || {
    status=$?
    if [[ $status != 3 ]]; then exit "$status"; fi
}
