#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Checks the registry of the meaning of the columns.
#
# .DESCRIPTION
# The registry of the columns says what a column means. Two things have
# to hold: every column it names has to exist, and every column a query
# reads has to be written down.
#
# The first is the drift of the registry: a column that was renamed
# leaves a registry that names a column that is not there.
#
# The second is the silence of the registry: a column that was added and
# read by a query has no meaning written down, and a null that means
# something is a rule of the code.
#
# The tool reads the queries through the compiler of the queries, and the
# compiler has to be the one the Makefile names: a compiler of another
# version parses the queries another way.
#
# .EXAMPLE
#   bash scripts/check-columns.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

cd "$MIUNO_BACKEND_DIR"
go run ./tools/columncheck -sqlc-version "$(make -s sqlc-version)"
printf 'check-columns: the registry names every column a query reads\n'
