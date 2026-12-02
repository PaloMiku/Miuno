#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Checks that the generated code of the queries is the code the compiler writes.
#
# .DESCRIPTION
# The queries of the port are compiled into Go. The compiler writes the
# code, and the tree keeps it. A tree whose kept code differs from the
# code the compiler writes is a tree whose queries are not the queries it
# runs.
#
# The check asks the compiler to compare the generated files with the
# files of the tree, which is what `sqlc diff` does. A missing compiler is
# a failure and not a skip, because a skipped check must never be
# reported as a passing gate.
#
# .EXAMPLE
#   bash scripts/check-sqlc.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

cd "$MIUNO_BACKEND_DIR"
if ! make sqlc-diff; then
    printf 'check-sqlc: the generated code differs from the code of the compiler\n' >&2
    printf '  run `make sqlc` and commit the result\n' >&2
    exit 1
fi
printf 'check-sqlc: the generated code is the code of the compiler\n'
