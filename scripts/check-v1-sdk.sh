#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Checks that the TypeScript client of the Miuno v1 API matches the registry.
#
# .DESCRIPTION
# The client at sdk/typescript/src/miuno.ts is the output of tools/v1sdk, which
# reads the description the server publishes at /api/miuno/v1/openapi.json.
# Both are generated from the registry of the endpoints, so a client that no
# longer matches the registry means that a route, a parameter or an answer
# changed without the client being written again; a hand edit of the generated
# file means that the client and the port disagree while both look correct.
# Either one fails here.
#
# The command needs no database and no Redis: the endpoints are registered in
# the image of the process. The workflow that types the client library also
# types this client, with the TypeScript of the client; that step needs the
# dependencies of web/, which this check does not.
#
# .EXAMPLE
#   bash scripts/check-v1-sdk.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

cd "$MIUNO_ROOT"
exec go run ./tools/v1sdk -check
