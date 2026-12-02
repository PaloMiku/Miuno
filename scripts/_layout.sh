#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Names the layout of the workspace, in the one place that owns it.
#
# .DESCRIPTION
# Every script that needs a sibling directory sources this file instead of
# building a path out of its own location. A directory that moves is one line
# here, not a hunt through the scripts.
#
# The scripts that run on a remote machine (wsl-backup.sh and
# miuno-deploy-release.sh) deliberately do not source it: they are copied to
# the machine that runs them, where this workspace does not exist.
#
# One repository holds the port, the client and the workspace. The history of
# the client before the independence cutover is the legacy/frontend branch;
# the port's own 286 commits are the legacy/backend branch. Those two
# branches are the only copies of that history, so they must not be deleted or
# force-pushed. The offline .git backups were removed once both were imported.
# deploy-artifacts/ is still a repository of its own, because the server
# consumes it through a post-receive hook.
#
# .EXAMPLE
#   . "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"
#   cd "$MIUNO_BACKEND_DIR"

_layout_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
MIUNO_ROOT=$(cd -- "$_layout_dir/.." && pwd)
unset _layout_dir

MIUNO_SCRIPTS_DIR=$MIUNO_ROOT/scripts
MIUNO_DOCS_DIR=$MIUNO_ROOT/docs

MIUNO_BACKEND_DIR=$MIUNO_ROOT
MIUNO_BACKEND_MAKEFILE=$MIUNO_BACKEND_DIR/Makefile
MIUNO_MIGRATIONS_DIR=$MIUNO_BACKEND_DIR/migrations
MIUNO_TOOLS_DIR=$MIUNO_BACKEND_DIR/tools
MIUNO_GENERATED_SCHEMA=$MIUNO_BACKEND_DIR/schema/schema.sql
MIUNO_TEST_PACKAGE_BUDGET=$MIUNO_BACKEND_DIR/test-package-budget.txt
MIUNO_FRONTEND_DIR=$MIUNO_ROOT/web
MIUNO_ARTIFACTS_DIR=$MIUNO_ROOT/deploy-artifacts
MIUNO_UPSTREAM_DIR=$MIUNO_ROOT/upstream
MIUNO_LEGACY_FRONTEND_REF=legacy/frontend

MIUNO_CLIENT_SRC=$MIUNO_FRONTEND_DIR/packages/frontend/src
MIUNO_CLIENT_VERSION=$MIUNO_FRONTEND_DIR/scripts/version.mjs
MIUNO_CLIENT_SPDX=$MIUNO_FRONTEND_DIR/scripts/check-spdx.mjs
MIUNO_CONTRACT_ALLOWLIST=$MIUNO_FRONTEND_DIR/scripts/contract-dynamic-allowlist.txt

MIUNO_LOCAL_DIR=$MIUNO_ROOT/.local
MIUNO_SCRATCH_DIR=$MIUNO_ROOT/scratch

MIUNO_SQLC_DIR=$MIUNO_BACKEND_DIR/sql
MIUNO_SQLC_YAML=$MIUNO_BACKEND_DIR/sqlc.yaml
MIUNO_GENERATED_SQLC=$MIUNO_BACKEND_DIR/internal/db/sqlc
MIUNO_GENERATED_SCHEMA_FINAL=$MIUNO_BACKEND_DIR/schema/final.sql
