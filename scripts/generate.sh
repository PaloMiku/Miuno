#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Writes every artifact the tools of the tree can write.
#
# .DESCRIPTION
# The code of the queries and the configuration of their compiler are written
# out of the tree itself.
#
# The parameter table and the base schema are Miuno-owned source captured at
# the independence cutover; they are not written here. The base schema is
# frozen, and the final schema is checked by `check-schema-final.sh` against a
# database.
#
# The artifacts are committed, and the checks of `scripts/dev.sh` compare them
# with the code. A run of this script that changes a file is a change that
# belongs in the same commit as the source that caused it.
#
# .EXAMPLE
#   bash scripts/generate.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

printf '== local artifacts ==\n'
make -s -C "$MIUNO_BACKEND_DIR" generate

printf 'generate: done; the base schema is frozen, and the final schema needs a database: bash scripts/check-schema-final.sh\n'
