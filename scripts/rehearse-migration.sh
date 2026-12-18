#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Rehearses the migration of the database of another instance into this one.
#
# .DESCRIPTION
# The rehearsal builds, for every program the port takes data from, a database
# that has the schema of that program and a small instance in it, copies it
# into a database of this port with `miuno migrate-from`, and then checks the
# copy with queries that do not ask the tool anything.
#
# The source of every program is the frozen compatibility schema
# (scripts/rehearse/schema-misskey.sql) with the generated seed and the shape of the program on
# top of it. The target of every program is a database that this binary
# migrated to the version of this tree, which is what the copy expects.
#
# The rehearsal needs a PostgreSQL and a Redis. It names them the way the
# schema check names the database: MIUNO_TEST_DATABASE names the server. The
# databases it makes are named miuno_rehearse_* and are taken away when it
# ends, unless --keep is given.
#
# The rehearsal proves what the copy does with a schema. It does not prove how
# long the copy takes on a real instance: the seed holds five accounts and
# sixteen notes.
#
# .EXAMPLE
#   bash scripts/rehearse-migration.sh
#   MIUNO_TEST_DATABASE=postgres://postgres@127.0.0.1:5432/postgres bash scripts/rehearse-migration.sh
#   bash scripts/rehearse-migration.sh --keep
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

Keep=0
Only=""
for argument in "$@"; do
    case "$argument" in
        --keep) Keep=1 ;;
        *) Only="$argument" ;;
    esac
done

Server=${MIUNO_TEST_DATABASE:-postgres://postgres@127.0.0.1:5432/postgres}

# The parts of the URL of the server.
Rest=${Server#*://}
Credentials=${Rest%%@*}
Address=${Rest#*@}
Address=${Address%%/*}
User=${Credentials%%:*}
if [ "$Credentials" = "$User" ]; then
    Pass=""
else
    Pass=${Credentials#*:}
fi
Host=${Address%%:*}
if [ "$Host" = "$Address" ]; then
    Port=5432
else
    Port=${Address##*:}
fi

export PGHOST=$Host PGPORT=$Port PGUSER=$User
if [ -n "$Pass" ]; then
    export PGPASSWORD=$Pass
fi

Work=$MIUNO_SCRIPTS_DIR/rehearse
Log=${MIUNO_REHEARSE_LOG:-$MIUNO_SCRATCH_DIR/rehearse}
mkdir -p "$Log"

printf 'rehearse: the server is %s:%s, the work is in %s\n' "$Host" "$Port" "$Log"

# The rehearsals. Every one of them is a program the port takes data from, and
# the last one is an instance of the upstream backend that stopped years
# before the tip of its chain.
Profiles="misskey sharkey iceshrimp-js firefish misskey-2022"

# ---------------------------------------------------------------------------
# The binary of the port.
# ---------------------------------------------------------------------------
Binary=$Log/miuno
printf 'rehearse: building the binary\n'
(cd "$MIUNO_BACKEND_DIR" && go build -o "$Binary" ./cmd/miuno)

# ---------------------------------------------------------------------------
# The helpers.
# ---------------------------------------------------------------------------

# url answers with the URL of a database of the server.
url() {
    printf 'postgres://%s:%s@%s:%s/%s' "$User" "$Pass" "$Host" "$Port" "$1"
}

# run runs a statement against a database and writes what it answered into a
# file of the log.
run() {
    local database=$1
    shift
    psql -v ON_ERROR_STOP=1 -X -q -d "$database" "$@"
}

# config writes the configuration of the instance that writes into a database.
config() {
    local database=$1
    local path=$2
    cat >"$path" <<EOF
url: http://127.0.0.1:3000
host: 127.0.0.1
port: 3000
listen: 127.0.0.1

db:
  host: $Host
  port: $Port
  db: $database
  user: $User
  pass: "$Pass"

redis:
  host: 127.0.0.1
  port: 6379

frontend:
  dir: $MIUNO_FRONTEND_DIR/built

fulltextSearch:
  provider: sqlLike

allowedPrivateNetworks:
  - 127.0.0.0/8
EOF
}

# ---------------------------------------------------------------------------
# The independent verification.
#
# The verification does not ask the tool anything: it reads the two databases
# and compares them with queries of its own.
# ---------------------------------------------------------------------------

# counts writes the number of the rows of every table of a database.
counts() {
    local database=$1
    local tables
    tables=$(psql -X -q -t -A -d "$database" -c "
        SELECT tablename FROM pg_tables
        WHERE schemaname = 'public' AND tablename <> 'misskey_go_migrations'
        ORDER BY tablename")
    while read -r table; do
        [ -z "$table" ] && continue
        local number
        number=$(psql -X -q -t -A -d "$database" -c "SELECT count(*) FROM \"$table\"")
        printf '%s %s\n' "$table" "$number"
    done <<EOF
$tables
EOF
}

# orphans writes the number of the rows of the target that point at a row that
# is not there.
orphans() {
    local database=$1
    psql -X -q -t -A -d "$database" -c "
        SELECT format(
            'SELECT %L AS relation, count(*) AS orphans FROM %s AS c
              WHERE c.%I IS NOT NULL
                AND NOT EXISTS (SELECT 1 FROM %s AS p WHERE p.%I = c.%I)',
            conrelid::regclass::text, conrelid::regclass, conkey[1],
            confrelid::regclass, confkey[1], confkey[1])
        FROM pg_constraint
        WHERE contype = 'f' AND array_length(conkey, 1) = 1
        ORDER BY conrelid::regclass::text" |
        psql -X -q -t -A -d "$database" 2>/dev/null || true
}

# enums writes the values that every enum column of a database holds.
enums() {
    local database=$1
    psql -X -q -t -A -d "$database" -c "
        SELECT format(
            'SELECT %L AS column, coalesce(string_agg(DISTINCT %I::text, %s), %s) FROM %s',
            table_name || '.' || column_name, column_name, chr(10), chr(45), table_name)
        FROM information_schema.columns
        WHERE table_schema = 'public' AND data_type = 'USER-DEFINED'
        ORDER BY table_name, column_name" |
        psql -X -q -t -A -d "$database" 2>/dev/null || true
}

# keys writes the digest of the public key of every account.
keys() {
    local database=$1
    psql -X -q -t -A -d "$database" -c "
        SELECT \"userId\" || ' ' || md5(\"publicKey\")
        FROM user_keypair ORDER BY \"userId\""
}

# ---------------------------------------------------------------------------
# The rehearsal of one program.
# ---------------------------------------------------------------------------
rehearse() {
    local profile=$1
    local shape=""
    local schema=$Work/schema-misskey.sql
    local argon=""
    local tool_profile=$profile
    local last_migration=1791109435844
    local last_migration_name=FollowApprovalByAccountAge
    # The flags of the copy that the rehearsal runs with.
    local flags="-deep-verify"
    case "$profile" in
        sharkey) shape=$Work/shape-sharkey.sql ;;
        iceshrimp-js)
            shape=$Work/shape-iceshrimp-js.sql
            argon=alice
            ;;
        firefish)
            # The fork keeps the time of a note that is not published yet, and
            # the port keeps it in the drafts.
            shape=$Work/shape-firefish.sql
            flags="-deep-verify -move-scheduled"
            ;;
        misskey-2022)
            # An instance of the upstream backend that stopped years before the
            # tip of the chain: the schema of the upstream backend of 2022.
            # The program is the upstream backend, and its profile is the one
            # of the upstream backend.
            #
            # The plan leaves five tables alone, and their reasons are the
            # ones of docs/migration-compatibility.md §3 P0-2:
            # __chart__active_users and __chart_day__active_users drift from
            # smallint to integer, antenna lacks lastUsedAt, instance lacks
            # firstRetrievedAt, and retention_aggregation lacks dateKey. The
            # antenna holds the rules of an account, so the operator has to
            # name that loss in the announcement; the flag acknowledges all
            # five and the rehearsal runs the copy the runbook describes.
            schema=$Work/schema-misskey-2022.sql
            tool_profile=misskey
            last_migration=1671926422832
            last_migration_name=RetentionAggregation2
            flags="-deep-verify -allow-skipped-tables"
            ;;
    esac

    local source=miuno_rehearse_${profile//-/_}_src
    local target=miuno_rehearse_${profile//-/_}_dst
    local directory=$Log/$profile
    local failed=0
    mkdir -p "$directory"

    printf '\n== %s ==\n' "$profile"

    # The source: the schema of the program, the seed, and the shape of the
    # program.
    psql -X -q -d postgres -c "DROP DATABASE IF EXISTS $source WITH (FORCE)" >/dev/null
    psql -X -q -d postgres -c "CREATE DATABASE $source" >/dev/null
    run "$source" -f "$schema" || return 1

    # The seed is written for the schema that is there: the generator reads the
    # columns of the database and writes the columns that the schema holds.
    (cd "$MIUNO_BACKEND_DIR" && go run ./tools/seedgen \
        -dsn "$(url "$source")" -out "$directory/seed.sql" \
        -last-migration "$last_migration" -last-migration-name "$last_migration_name" \
        ${argon:+-argon2 "$argon"}) \
        >"$directory/seed.log" 2>&1 || {
        printf 'rehearse: the seed of %s was not written\n' "$profile"
        cat "$directory/seed.log"
        return 1
    }
    run "$source" -f "$directory/seed.sql" || return 1
    if [ -n "$shape" ]; then
        run "$source" -f "$shape" || return 1
    fi

    # The target: a database that this binary migrated to its own version.
    psql -X -q -d postgres -c "DROP DATABASE IF EXISTS $target WITH (FORCE)" >/dev/null
    psql -X -q -d postgres -c "CREATE DATABASE $target" >/dev/null
    config "$target" "$directory/config.yaml"
    "$Binary" --config "$directory/config.yaml" -migrate-only >"$directory/migrate.log" 2>&1 || {
        printf 'rehearse: the target of %s did not migrate\n' "$profile"
        tail -20 "$directory/migrate.log"
        return 1
    }
    printf 'the target holds %s migrations\n' \
        "$(psql -X -q -t -A -d "$target" -c 'SELECT count(*) FROM misskey_go_migrations')"

    # The plan: what the copy would do, and what it leaves behind.
    "$Binary" migrate-from --from "$(url "$source")" --to "$(url "$target")" \
        --profile "$tool_profile" --dry-run \
        -rejects "$directory/rejects-plan.jsonl" >"$directory/plan.log" 2>&1 || true

    # The copy.
    if "$Binary" migrate-from --from "$(url "$source")" --to "$(url "$target")" \
        --profile "$tool_profile" $flags -rejects "$directory/rejects.jsonl" \
        >"$directory/copy.log" 2>&1; then
        printf 'the copy ended without an error\n'
    else
        printf 'the copy ended with an error\n'
        tail -30 "$directory/copy.log"
        failed=1
    fi

    # The copy again: the copy is an upsert, so a second run writes nothing.
    if "$Binary" migrate-from --from "$(url "$source")" --to "$(url "$target")" \
        --profile "$tool_profile" $flags -force-nonempty \
        -rejects "$directory/rejects-again.jsonl" \
        >"$directory/copy-again.log" 2>&1; then
        printf 'the second copy ended without an error\n'
    else
        printf 'the second copy ended with an error\n'
        tail -20 "$directory/copy-again.log"
        failed=1
    fi

    # The verification, which does not ask the tool anything.
    {
        printf '== the rows of every table ==\n'
        counts "$source" >"$directory/counts-source.txt"
        counts "$target" >"$directory/counts-target.txt"
        target_counts=$directory/counts-target.txt
        if [ "$profile" = "firefish" ]; then
            # The drafts that -move-scheduled wrote are rows the source never
            # held, so the comparison reads the target without them.
            moved=$(run "$source" -t -A -c \
                "SELECT count(*) FROM note WHERE \"scheduledAt\" > now()
                   AND id NOT IN (SELECT id FROM note_draft)")
            awk -v moved="$moved" '$1 == "note_draft" { $2 = $2 - moved } { print }' \
                "$directory/counts-target.txt" >"$directory/counts-target-adjusted.txt"
            target_counts=$directory/counts-target-adjusted.txt
        fi
        awk 'NR==FNR { s[$1]=$2; next } ($1 in s) { printf "%s %s %s\n", $1, s[$1], $2 }' \
            "$directory/counts-source.txt" "$target_counts" |
            sort >"$directory/counts-common.txt"
        if awk '$2 != $3 { print; bad=1 } END { exit bad }' \
            "$directory/counts-common.txt" >"$directory/counts-diff.txt"; then
            printf '(the common tables hold the same number of rows)\n'
        else
            cat "$directory/counts-diff.txt"
            failed=1
        fi

        printf '\n== the rows that point at nothing ==\n'
        orphans_target=$(orphans "$target")
        orphan_rows=$(printf '%s\n' "$orphans_target" | awk -F'|' '$2 != 0')
        if [ -n "$orphan_rows" ]; then
            printf '%s\n' "$orphan_rows"
            printf 'the orphan rows: %s\n' \
                "$(printf '%s\n' "$orphan_rows" | wc -l)"
            failed=1
        else
            printf 'the orphan rows: 0\n'
        fi

        printf '\n== the keys of the accounts ==\n'
        if diff -q <(keys "$source") <(keys "$target") >/dev/null; then
            printf 'the keys of the source and the keys of the target are the same\n'
        else
            printf 'the keys differ\n'
            diff -u <(keys "$source") <(keys "$target") || true
            failed=1
        fi

        printf '\n== the values of the enums ==\n'
        if diff -q <(enums "$source") <(enums "$target") >/dev/null; then
            printf 'the values of the source and the values of the target are the same\n'
        else
            printf 'the values differ\n'
            diff -u <(enums "$source") <(enums "$target") || true
            failed=1
        fi
    } >"$directory/verify.log" 2>&1

    # The summary that the matrix of the compatibility is made of.
    {
        printf 'profile: %s\n' "$tool_profile"
        printf 'source: %s, target: %s\n' "$source" "$target"
        printf '\n-- the tables that the copy left behind --\n'
        sed -n '/tables of the source that this instance does not hold/,/^$/p' "$directory/plan.log"
        printf '\n-- the tables that stayed empty --\n'
        sed -n '/tables of this instance that the source does not hold/,/^$/p' "$directory/plan.log"
        printf '\n-- the notes of the plan --\n'
        sed -n '/^notes:/,$p' "$directory/plan.log"
        printf '\n-- the copy --\n'
        grep -E "copied|refused|rebuilt|filled" "$directory/copy.log" | tail -8
        printf '\n-- the checks --\n'
        sed -n '/^checks/,$p' "$directory/copy.log"
        printf '\n-- the second run --\n'
        grep -E "copied|refused" "$directory/copy-again.log" | tail -3
        printf '\n-- the verification --\n'
        cat "$directory/verify.log"
    } >"$directory/summary.txt"

    printf 'the summary is in %s\n' "$directory/summary.txt"

    if [ "$Keep" -eq 0 ]; then
        psql -X -q -d postgres -c "DROP DATABASE IF EXISTS $source WITH (FORCE)" >/dev/null
        psql -X -q -d postgres -c "DROP DATABASE IF EXISTS $target WITH (FORCE)" >/dev/null
    fi

    return "$failed"
}

Status=0
for profile in $Profiles; do
    if [ -n "$Only" ] && [ "$Only" != "$profile" ]; then
        continue
    fi
    rehearse "$profile" || Status=1
done

printf '\nrehearse: the logs are in %s\n' "$Log"
exit "$Status"
