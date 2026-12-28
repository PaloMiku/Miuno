#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Deploys the tree of the workspace to the instance of WSL.
#
# .DESCRIPTION
# The instance of WSL runs a binary out of /opt/miuno/bin and serves a build
# of the frontend out of /opt/miuno/frontend/dist. Both of them come from this
# repository and from the repository of the frontend next to it, and a change
# in either of them is not on the instance until this script runs.
#
# The script runs in this order:
#
#   1. the build of the binary, with the version of the checkout in it
#   2. the database migration compatibility check, before anything stops
#   3. the backup of the database, the binary and the build of the frontend
#   4. the copy of the build of the frontend into the instance
#   5. the installation of the binary and the restart of the service
#   6. the check of the instance, which fails the script when the instance
#      does not answer
#
# The build of the frontend is not made here: it needs node and pnpm, and
# they are not on this machine. The build is copied from the directory that
# `scripts/frontend-assets.sh` writes it into.
#
# The script runs as root, because it stops a service and writes into
# /opt.
#
# .PARAMETER FrontendDir
# The directory that holds the build of the frontend, in the layout that the
# backend reads it: vite, embed_vite, dist, sw and client.
#
# .EXAMPLE
#   bash scripts/wsl-deploy.sh
#   bash scripts/wsl-deploy.sh -FrontendDir /home/palomiku/Projects/Miuno/web/built
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"
RepoRoot=$MIUNO_BACKEND_DIR

Root=/opt/miuno
Service=miuno.service
Config=/etc/miuno/config.yaml
FrontendDir=$MIUNO_FRONTEND_DIR/built

while [ $# -gt 0 ]; do
    case "$1" in
        -FrontendDir)
            FrontendDir=$2
            shift 2
            ;;
        *)
            echo "unknown argument: $1" >&2
            exit 2
            ;;
    esac
done

cd "$RepoRoot"

# 1. the build of the binary.
#
# The build writes the version of the checkout into the binary, so that the
# instance answers with the version of the tree it was built from and not with
# the version of the development build.
OUT=$(mktemp)
trap 'rm -f "$OUT"' EXIT
OUT="$OUT" bash "$MIUNO_SCRIPTS_DIR/build.sh"

# 2. the compatibility check of the database.
#
# The new binary reads the migration history of the running database without
# changing it. A database too old for this release fails the deploy before the
# backup is taken or the service is stopped.
"$OUT" -check-migrations -config "$Config"

# 3. the backup.
#
# The backup is made before anything is changed, because the change that this
# script makes is the one that a rollback needs a backup for.
bash "$MIUNO_SCRIPTS_DIR/wsl-backup.sh"

# 4. the copy of the build of the frontend.
#
# The copy is made into a directory of its own and is put in place after it
# is complete, because a copy that was cut short leaves an instance that
# serves a frontend of half a build, and the browser of the user sees a blank
# page without saying why.
Staging=$(mktemp -d /opt/miuno/frontend/.dist-staging-XXXXXX)
trap 'rm -rf "$Staging" "$OUT"' EXIT

for tree in vite embed_vite dist sw client; do
    if [ ! -d "$FrontendDir/$tree" ]; then
        echo "the build of the frontend is not there: $FrontendDir/$tree" >&2
        exit 1
    fi
    cp -a "$FrontendDir/$tree" "$Staging/$tree"
done

if [ ! -f "$Staging/vite/manifest.json" ]; then
    echo "the manifest of the build of the frontend is not there" >&2
    exit 1
fi
if [ ! -f "$Staging/vite/loader/boot.js" ]; then
    echo "the bootloader of the frontend is not there" >&2
    exit 1
fi

chown -R miuno:miuno "$Staging"

# 5. the installation of the binary and the restart of the service.
#
# The binary is put in place under a name of its own and is moved over the
# one that is running, so that a moment of the service is never a moment of a
# binary that is half written.
#
# The binary that is running is copied aside before it is replaced, so that it
# is there to be put back when the new one does not answer.
cp -a "$Root/bin/miuno" "$Root/bin/miuno.bak-$(date +%Y%m%d-%H%M%S)"
install -o miuno -g miuno -m 0755 "$OUT" "$Root/bin/miuno.new"
mv -f "$Root/bin/miuno.new" "$Root/bin/miuno"

rm -rf "$Root/frontend/dist.old"
if [ -d "$Root/frontend/dist" ]; then
    mv "$Root/frontend/dist" "$Root/frontend/dist.old"
fi
mv "$Staging" "$Root/frontend/dist"

systemctl restart "$Service"

# The build of the frontend that the instance served before is put back to
# the side, and it is deleted once the instance answers, so that a failure
# after the restart can be undone by hand and a success leaves no copy of
# half a gigabyte behind.
Rollback() {
    if [ -d "$Root/frontend/dist.old" ]; then
        rm -rf "$Root/frontend/dist"
        mv "$Root/frontend/dist.old" "$Root/frontend/dist"
    fi
    systemctl restart "$Service"
}

# 6. the check of the instance.
#
# The instance is given a moment to open its port, and it is asked for its
# health and for its version. A script that deploys and does not check has
# only moved the failure somewhere else.
for _ in $(seq 1 30); do
    if curl -fsS -o /dev/null http://127.0.0.1:3000/healthz 2>/dev/null; then
        break
    fi
    sleep 1
done

if ! curl -fsS http://127.0.0.1:3000/healthz >/dev/null; then
    echo "the instance does not answer on /healthz" >&2
    systemctl status "$Service" --no-pager >&2 || true
    Rollback
    exit 1
fi

echo "the instance answers"
/opt/miuno/bin/miuno --version

# The instance answers, so the build it served before is not needed anymore.
rm -rf "$Root/frontend/dist.old"

# Keep a small number of binary backups so repeated deploys do not fill the
# disk with copies of old binaries.
if compgen -G "$Root/bin/miuno.bak-*" >/dev/null; then
    ls -1t "$Root/bin"/miuno.bak-* | tail -n +4 | xargs -r rm -f --
fi
