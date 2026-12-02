#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Runs every check the single agent needs before a commit.
#
# .DESCRIPTION
# One repository means one gate. The version, the contract between the client
# and the port, the structural checks of the tree, the shipping checks of the
# client, and the build, vet and tests of the Go tree run in the order that
# fails cheapest first.
#
# The lint of the client checks its packages, so it needs the dependencies of
# the client. They are installed once, in web/, with
# pnpm install. A missing dependency is an error here, not a skip.
#
# That lint is also the one check that costs a minute on a cold cache, which
# is too long for the loop of editing a file and running the gate again.
# --fast leaves it out and says so in its answer. Every other check runs, so
# the answer of --fast is "everything but the lint of the client", never
# "the gate". A commit is still made against the whole gate.
#
# --db also runs the tests that carry the dbtest tag and the check of the
# schema of the instance. They need a PostgreSQL that the environment names;
# a missing variable is an error here, not a skip, because a skipped test
# must never be reported as a passing gate.
#
# .EXAMPLE
#   bash scripts/dev.sh
#   bash scripts/dev.sh --fast
#   MIUNO_TEST_DATABASE=postgres://…/postgres bash scripts/dev.sh --db
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

WithDb=0
Fast=0
for argument in "$@"; do
    case "$argument" in
        --db) WithDb=1 ;;
        --fast) Fast=1 ;;
        *)
            printf 'dev: unknown argument %s\n' "$argument" >&2
            exit 2
            ;;
    esac
done

printf '== version ==\n'
bash "$MIUNO_SCRIPTS_DIR/version.sh"

printf '== version consistency ==\n'
bash "$MIUNO_SCRIPTS_DIR/check-version.sh"

printf '== client contract ==\n'
bash "$MIUNO_SCRIPTS_DIR/check-contract.sh"

printf '== api description ==\n'
bash "$MIUNO_SCRIPTS_DIR/check-openapi.sh"

printf '== v1 client ==\n'
bash "$MIUNO_SCRIPTS_DIR/check-v1-sdk.sh"

printf '== visual identity ==\n'
bash "$MIUNO_SCRIPTS_DIR/check-miuno-brand-assets.sh"

printf '== structure ==\n'
bash "$MIUNO_SCRIPTS_DIR/check-upstream.sh"
bash "$MIUNO_SCRIPTS_DIR/check-migrations.sh"
bash "$MIUNO_SCRIPTS_DIR/check-generated.sh"
bash "$MIUNO_SCRIPTS_DIR/check-sqlc.sh"
bash "$MIUNO_SCRIPTS_DIR/check-sql-audit.sh"
bash "$MIUNO_SCRIPTS_DIR/check-columns.sh"
bash "$MIUNO_SCRIPTS_DIR/check-test-ratchet.sh"
bash "$MIUNO_SCRIPTS_DIR/check-test-ratchet.test.sh"
node --test "$MIUNO_SCRIPTS_DIR/check-backend-acceptance.test.mjs"
node "$MIUNO_CLIENT_SPDX"

# The shipping gate of the client lints the packages of the client, so it needs
# the dependencies of the client. They are installed once, in web/, with
# pnpm install. A missing dependency is an error here, not a skip: a skipped
# check must never be reported as a passing gate.
printf '== client: scripts ==\n'
node --test "$MIUNO_FRONTEND_DIR"/scripts/*.test.mjs

if [ "$Fast" -eq 1 ]; then
    printf '== client: lint (not run: --fast) ==\n'
else
    printf '== client: lint ==\n'
    (cd "$MIUNO_FRONTEND_DIR" && pnpm lint)
fi

printf '== port: build, vet, test ==\n'
(
    cd "$MIUNO_BACKEND_DIR"
    go build ./cmd/... ./internal/... ./tools/...
    go vet ./cmd/... ./internal/... ./tools/...
    go test ./cmd/... ./internal/... ./tools/...
)

if [ "$WithDb" -eq 1 ]; then
    printf '== port: tests that need a database ==\n'
    : "${MIUNO_TEST_DATABASE:?dev: --db needs MIUNO_TEST_DATABASE}"
    (cd "$MIUNO_BACKEND_DIR" && go test -tags dbtest ./cmd/... ./internal/... ./tools/...)
    bash "$MIUNO_SCRIPTS_DIR/check-schema-final.sh"
fi

if [ "$Fast" -eq 1 ]; then
    printf 'dev: the fast gate is green; the lint of the client did not run\n'
    printf 'dev: run `bash scripts/dev.sh` before a commit\n'
else
    printf 'dev: the gate is green\n'
fi
