#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Checks that the SQL of the Go sources matches the audited baseline.
#
# .DESCRIPTION
# The zero plan of the SQL (docs/plan/sql-zero-plan.md) keeps the count
# of the SQL that the Go sources carry as an audited fact: the scanner
# tools/sqlaudit recounts the findings, and the baseline states what each
# finding is. A finding outside the baseline is SQL that nobody has read
# and decided on, and a baseline entry without a finding is an audit of
# something that is not there.
#
# A missing finding is a change of an audited query, so it is a failure
# and not a warning: the audit follows the query, not the file.
#
# .EXAMPLE
#   bash scripts/check-sql-audit.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

cd "$MIUNO_BACKEND_DIR"
if ! go run ./tools/sqlaudit -check; then
    printf 'check-sql-audit: the SQL of the Go sources does not match the audit\n' >&2
    printf '  extend tools/sqlaudit/baseline.json per finding, or fix the sources\n' >&2
    exit 1
fi
printf 'check-sql-audit: the SQL of the Go sources matches the audit\n'
