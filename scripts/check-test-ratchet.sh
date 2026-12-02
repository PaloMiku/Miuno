#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Keeps the number of tested packages and of test files from falling.
#
# .DESCRIPTION
# A package with no test is a package the gate cannot speak about, and a test
# file removed from a package that keeps others is just as easy to miss. Two
# floors sit in the tree rather than in a promise: removing a test lowers one
# of them and fails the check, and adding one needs no permission. Lowering a
# floor has to happen in the same commit that removes the test, so the tree
# only records a decision somebody made.
#
# The count of packages asks go list for both kinds of test file. An external
# test package is a test of the package too, and the three that the tree has
# would be lost by asking for TestGoFiles alone. The count of files reads the
# tree, not the index, so a deletion that has not been staged is still seen.
#
# .EXAMPLE
#   bash scripts/check-test-ratchet.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

if [ ! -f "$MIUNO_TEST_PACKAGE_BUDGET" ]; then
    printf 'check-test-ratchet: the floor file is missing: %s\n' "$MIUNO_TEST_PACKAGE_BUDGET" >&2
    exit 1
fi

Budget=$(cat "$MIUNO_TEST_PACKAGE_BUDGET")
PackagesFloor=$(printf '%s\n' "$Budget" | sed -n 's/^packages: *//p')
FilesFloor=$(printf '%s\n' "$Budget" | sed -n 's/^files: *//p')

if [ -z "$PackagesFloor" ] || [ -z "$FilesFloor" ]; then
    printf 'check-test-ratchet: the floor file names no packages or files\n' >&2
    exit 1
fi

Packages=$(cd "$MIUNO_BACKEND_DIR" && \
    go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./cmd/... ./internal/... ./tools/... | grep -c . || true)
Files=$(find "$MIUNO_BACKEND_DIR" \
    \( -path "$MIUNO_UPSTREAM_DIR" -o -path "$MIUNO_ARTIFACTS_DIR" -o -path "$MIUNO_FRONTEND_DIR" -o -path "$MIUNO_LOCAL_DIR" -o -path "$MIUNO_SCRATCH_DIR" \) -prune -o \
    -type f -name '*_test.go' -print | wc -l)

Bad=0
if (( Packages < PackagesFloor )); then
    printf 'check-test-ratchet: only %s packages carry tests, the floor is %s\n' \
        "$Packages" "$PackagesFloor" >&2
    Bad=1
fi
if (( Files < FilesFloor )); then
    printf 'check-test-ratchet: only %s test files remain, the floor is %s\n' \
        "$Files" "$FilesFloor" >&2
    Bad=1
fi
if [ "$Bad" -ne 0 ]; then
    printf '  restore the test, or lower the floor in the same commit\n' >&2
    exit 1
fi

printf 'check-test-ratchet: %s packages and %s test files, the floor is %s/%s\n' \
    "$Packages" "$Files" "$PackagesFloor" "$FilesFloor"
