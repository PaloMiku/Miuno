#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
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
# The output is `bin/miuno`, which .gitignore leaves out of the tree.
#
# .EXAMPLE
#   bash scripts/build.sh
#   OUT=miuno.exe bash scripts/build.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"
RepoRoot=$MIUNO_BACKEND_DIR
cd "$RepoRoot" || exit 1

Version=$(bash "$MIUNO_SCRIPTS_DIR/version.sh")
Out=${OUT:-"$RepoRoot/bin/miuno"}

mkdir -p "$(dirname -- "$Out")"

go build -trimpath \
    -ldflags "-X github.com/PaloMiku/miuno/internal/appinfo.Version=$Version" \
    -o "$Out" ./cmd/miuno

printf 'built %s %s\n' "$Out" "$Version"
