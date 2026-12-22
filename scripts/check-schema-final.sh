#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Checks that the schema of the instance is the schema the snapshot and migrations make.
#
# .DESCRIPTION
# The compiler of the queries reads schema/final.sql, which is the
# installation snapshot with the migrations of the port applied on top of
# it. The file is written by the tool, and a file that was written by hand
# differs from the one the tool writes.
#
# The check needs a PostgreSQL, because the schema of the instance is a
# thing a database holds. The environment names the server.
#
# The tool dumps the schema with pg_dump, so the machine needs a client of
# PostgreSQL that is not older than the server.
#
# The tool makes a database of its own and takes it away when it is done.
# The name of that database is named by the check and is not read out of
# the URL of the server: the name of a database in a URL is the path of the
# URL, and a query of the URL may carry a slash of its own, so a name read
# out of a URL is a name that can be wrong. A wrong name is not a failed
# check, it is a dropped database: the tool drops the database it is given
# with FORCE, which closes the sessions of the people who are in it.
#
# The dump is written to a file of its own and compared with the file of
# the tree, so that a check that fails leaves the tree as it was.
#
# .EXAMPLE
#   MIUNO_TEST_DATABASE=postgres://…/postgres bash scripts/check-schema-final.sh
set -eu
set -o pipefail

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

: "${MIUNO_TEST_DATABASE:?check-schema-final: MIUNO_TEST_DATABASE must name a PostgreSQL server}"

# The name of the database the check makes. The tool refuses a name that is
# not of this shape, and the check refuses a tool that names another one.
database=miuno_schema_final

case "$MIUNO_TEST_DATABASE" in
    *://*) ;;
    *)
        printf 'check-schema-final: MIUNO_TEST_DATABASE must be a URL that names a server\n' >&2
        exit 1
        ;;
esac

printf 'check-schema-final: the database of the check is %s\n' "$database"

dump=$(mktemp)
log=$(mktemp)
trap 'rm -f "$dump" "$log"' EXIT

cd "$MIUNO_BACKEND_DIR"
go run ./tools/schemadump \
    -dsn "$MIUNO_TEST_DATABASE" \
    -database-name "$database" \
    -out "$dump" \
    -drop 2>&1 | tee "$log"

case "$(cat "$log")" in
    *"the database of this run is $database"*) ;;
    *)
        printf 'check-schema-final: the tool did not name the database %s, and the check refuses to go on\n' "$database" >&2
        exit 1
        ;;
esac

if ! diff -u --label schema/final.sql --label 'the schema the snapshot and migrations make' schema/final.sql "$dump"; then
    printf 'check-schema-final: the schema of the instance differs from the one the snapshot and migrations make\n' >&2
    exit 1
fi
printf 'check-schema-final: the schema of the instance is the schema the snapshot and migrations make\n'
