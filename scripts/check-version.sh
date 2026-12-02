#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Checks that the port and the client answer the same version.
#
# .DESCRIPTION
# The release names one version in this one repository, and the version of a
# checkout is computed from its own history. The two scripts that answer it are
# edited apart, so the check compares them with a fixed MIUNO_VERSION, which is
# the value the pipeline passes. This is the version half of the retired
# lineage gate: Miuno no longer follows an upstream commit, but the port and
# the client still ship as one release.
#
# .EXAMPLE
#   bash scripts/check-version.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

BackendVersion=$(MIUNO_VERSION=0.0.0-check bash "$MIUNO_SCRIPTS_DIR/version.sh")
ClientVersion=$(MIUNO_VERSION=0.0.0-check node "$MIUNO_CLIENT_VERSION")
if [ "$BackendVersion" != "$ClientVersion" ]; then
    printf 'check-version: the version scripts answer different versions: %s and %s\n' \
        "$BackendVersion" "$ClientVersion" >&2
    exit 1
fi

printf 'check-version: the port and the client answer %s\n' "$BackendVersion"
