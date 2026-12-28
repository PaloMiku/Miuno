#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Regenerates schema/final.sql and the query code, then runs the full gate.
#
# .DESCRIPTION
# One command after adding a migration: dump the schema the snapshot and
# migrations make, regenerate sqlc configuration and code, and run the gate
# with the database schema check.
#
# The database named by MIUNO_TEST_DATABASE is used as a disposable
# PostgreSQL 18 server; the tool creates and removes miuno_schema_final.
#
# .EXAMPLE
#   MIUNO_TEST_DATABASE=postgres://…/postgres bash scripts/refresh-schema.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

: "${MIUNO_TEST_DATABASE:?refresh-schema: MIUNO_TEST_DATABASE must name a PostgreSQL server}"

cd "$MIUNO_BACKEND_DIR"
go run ./tools/schemadump \
    -dsn "$MIUNO_TEST_DATABASE" \
    -database-name miuno_schema_final \
    -drop
make -s sqlc-config
make -s sqlc
bash "$MIUNO_SCRIPTS_DIR/dev.sh" --db
