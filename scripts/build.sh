#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Builds the binary with the version of the checkout.
#
# .DESCRIPTION
# The version is not a constant of the tree: the tag names it, and the build
# writes it into the binary (see scripts/version.sh). A binary that is built by
# hand without it answers the development version, which is why this script
# exists rather than a comment that tells the operator to pass -ldflags.
#
# MIUNO_STRIP=1 preserves the production image's stripped-symbol build; the
# default keeps symbols and debug information in local and release binaries.
#
# The output is `bin/miuno`, which .gitignore leaves out of the tree.
#
# .EXAMPLE
#   bash scripts/build.sh
#   OUT=miuno.exe bash scripts/build.sh
#   MIUNO_STRIP=1 bash scripts/build.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"
RepoRoot=$MIUNO_BACKEND_DIR
cd "$RepoRoot" || exit 1

Version=$(bash "$MIUNO_SCRIPTS_DIR/version.sh")
Commit=${MIUNO_COMMIT:-${GITHUB_SHA:-}}
if [ -z "$Commit" ]; then
    Commit=$(git rev-parse --verify HEAD 2>/dev/null || printf 'unknown')
fi
if [ "$Commit" != unknown ] && [[ ! "$Commit" =~ ^[[:xdigit:]]{40}$ ]]; then
    printf 'build: expected a full 40-character commit SHA or unknown; set MIUNO_COMMIT explicitly\n' >&2
    exit 2
fi
Out=${OUT:-"$RepoRoot/bin/miuno"}
LinkerFlags="-X github.com/PaloMiku/miuno/internal/appinfo.Version=$Version -X github.com/PaloMiku/miuno/internal/appinfo.Commit=$Commit"
case ${MIUNO_STRIP:-0} in
    0) ;;
    1) LinkerFlags="-s -w $LinkerFlags" ;;
    *)
        printf 'build: MIUNO_STRIP must be 0 or 1\n' >&2
        exit 2
        ;;
esac

mkdir -p "$(dirname -- "$Out")"

go build -trimpath \
    -ldflags "$LinkerFlags" \
    -o "$Out" ./cmd/miuno

printf 'built %s %s commit=%s\n' "$Out" "$Version" "$Commit"
