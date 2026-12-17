#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Starts the local development of the client with a backend and hot reload.
#
# .DESCRIPTION
# The browser speaks to the address of the instance. The proxy on that address
# sends /vite/ to Vite and everything else to the backend, so the document, the
# API and the streaming API are the ones of the real backend while the client
# is rebuilt on every save.
#
#     browser :3000 ──┬─ /vite/*  → Vite   :5173
#                     └─ others   → backend :3001
#
# The build of the frontend is not used in this mode. The backend writes the
# development document (the one that asks for /vite/@vite/client) when its
# frontend directory holds no vite/manifest.json, so this script points the
# development configuration at an empty directory and mounts only the locale
# JSON there. The client files that are not modules (illustrations, sounds)
# are served from the source assets directory that the configuration names as
# clientDir, so a changed or new picture shows up without a build.
#
# The backend is not a set of modules, so it cannot be hot-replaced the way
# Vite replaces the client. scripts/dev-backend.mjs watches its sources
# instead: a save builds the binary beside the running one and restarts the
# process, and a save that does not compile leaves the running backend alone.
# MIUNO_BACKEND_WATCH=0 turns the restart off when a debugger owns the
# process.
#
# The local files this script writes are ignored by git:
#
#     .config.local.yaml
#     web/.config/default.yml
#     frontend/dev/
#     web/built/
#     .local/dev/
#
# .EXAMPLE
#   bash scripts/frontend-dev.sh
#   MIUNO_DEV_PORT=8080 bash scripts/frontend-dev.sh
#   MIUNO_BACKEND_WATCH=0 bash scripts/frontend-dev.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

DevPort=${MIUNO_DEV_PORT:-3000}
BackendPort=${MIUNO_BACKEND_PORT:-3001}
VitePort=${MIUNO_VITE_PORT:-5173}
BackendWatch=${MIUNO_BACKEND_WATCH:-1}

DevDir=$MIUNO_ROOT/frontend/dev
LogDir=$MIUNO_LOCAL_DIR/dev
Config=$MIUNO_ROOT/.config.local.yaml
FrontendConfig=$MIUNO_FRONTEND_DIR/.config/default.yml
PackageDir=$MIUNO_FRONTEND_DIR/packages/frontend

die() {
    printf 'frontend-dev: %s\n' "$1" >&2
    exit 1
}

command -v node >/dev/null 2>&1 || die 'node is not on PATH'
command -v go >/dev/null 2>&1 || die 'go is not on PATH'
command -v curl >/dev/null 2>&1 || die 'curl is not on PATH'
[ -d "$MIUNO_FRONTEND_DIR/node_modules" ] || die "the client dependencies are not installed; run pnpm install in $MIUNO_FRONTEND_DIR"
[ -f "$MIUNO_ROOT/.config.yaml" ] || die "the instance configuration is not there; create $MIUNO_ROOT/.config.yaml first"

MIUNO_VERSION=$(node "$MIUNO_CLIENT_VERSION")
export MIUNO_VERSION

mkdir -p "$LogDir" "$DevDir" "$MIUNO_FRONTEND_DIR/.config"

if [ ! -f "$FrontendConfig" ]; then
    printf 'url: http://127.0.0.1:%s\n' "$DevPort" > "$FrontendConfig"
fi

if [ ! -f "$Config" ]; then
    cp "$MIUNO_ROOT/.config.yaml" "$Config"
    MIUNO_ROOT="$MIUNO_ROOT" MIUNO_CONFIG="$Config" MIUNO_BACKEND_PORT="$BackendPort" python3 - <<'PY'
import os
from pathlib import Path

root = Path(os.environ['MIUNO_ROOT'])
path = Path(os.environ['MIUNO_CONFIG'])
backend_port = os.environ['MIUNO_BACKEND_PORT']

lines = []
in_frontend = False
for line in path.read_text().splitlines():
    if line == 'frontend:':
        in_frontend = True
    elif in_frontend and line and not line.startswith(' '):
        in_frontend = False

    if line == 'port: 3000':
        lines.append(f'port: {backend_port}')
        continue

    if in_frontend and line.startswith('  dir:'):
        lines.append(f'  dir: {root}/frontend/dev')
        lines.append(f'  clientDir: {root}/web/packages/frontend/assets')
        continue

    lines.append(line)

path.write_text('\n'.join(lines) + '\n')
PY
fi

printf '== locales ==\n'
(cd "$MIUNO_FRONTEND_DIR" && pnpm --filter i18n build)

I18nPid=''

rm -rf "$DevDir/dist"
ln -s "$MIUNO_FRONTEND_DIR/built/_frontend_dist_" "$DevDir/dist"

printf '== backend ==\n'
(cd "$MIUNO_BACKEND_DIR" && OUT="$LogDir/miuno" bash "$MIUNO_SCRIPTS_DIR/build.sh")

BackendPid=''
VitePid=''
ProxyPid=''

cleanup() {
    trap - EXIT INT TERM
    for pid in "$ProxyPid" "$VitePid" "$I18nPid" "$BackendPid"; do
        [ -n "$pid" ] && kill "$pid" 2>/dev/null || true
    done
    wait 2>/dev/null || true
}
trap cleanup EXIT INT TERM

(
    cd "$MIUNO_FRONTEND_DIR/packages/i18n"
    PATH="$PWD/node_modules/.bin:$MIUNO_FRONTEND_DIR/node_modules/.bin:$PATH"
    export PATH
    exec node_modules/.bin/tsx ./build.ts --watch --no-clean
) > "$LogDir/i18n.log" 2>&1 &
I18nPid=$!

if [ "$BackendWatch" -eq 1 ]; then
    (cd "$MIUNO_BACKEND_DIR" && exec node "$MIUNO_SCRIPTS_DIR/dev-backend.mjs" \
        --dir "$MIUNO_BACKEND_DIR" --bin "$LogDir/miuno" --config "$Config") > "$LogDir/backend.log" 2>&1 &
else
    (cd "$MIUNO_BACKEND_DIR" && exec "$LogDir/miuno" -config "$Config") > "$LogDir/backend.log" 2>&1 &
fi
BackendPid=$!

(
    cd "$PackageDir"
    MIUNO_VITE_PORT=$VitePort exec node_modules/.bin/vite
) > "$LogDir/vite.log" 2>&1 &
VitePid=$!

wait_for() {
    name=$1
    pid=$2
    url=$3
    for _ in $(seq 1 60); do
        if ! kill -0 "$pid" 2>/dev/null; then
            printf 'frontend-dev: %s process exited before becoming ready\n' "$name" >&2
            tail -20 "$LogDir/$name.log" >&2 || true
            return 1
        fi
        if curl -fsS -o /dev/null "$url" 2>/dev/null; then
            if kill -0 "$pid" 2>/dev/null; then
                printf '   %s ready\n' "$name"
                return 0
            fi
        fi
        sleep 1
    done
    printf 'frontend-dev: %s did not answer at %s\n' "$name" "$url" >&2
    tail -20 "$LogDir/$name.log" >&2 || true
    return 1
}

wait_for_log() {
    name=$1
    pid=$2
    message=$3
    for _ in $(seq 1 60); do
        if ! kill -0 "$pid" 2>/dev/null; then
            printf 'frontend-dev: %s process exited before becoming ready\n' "$name" >&2
            tail -20 "$LogDir/$name.log" >&2 || true
            return 1
        fi
        if grep -Fq "$message" "$LogDir/$name.log" 2>/dev/null; then
            printf '   %s ready\n' "$name"
            return 0
        fi
        sleep 1
    done
    printf 'frontend-dev: %s did not become ready\n' "$name" >&2
    tail -20 "$LogDir/$name.log" >&2 || true
    return 1
}

wait_for backend "$BackendPid" "http://127.0.0.1:$BackendPort/healthz"
wait_for vite "$VitePid" "http://127.0.0.1:$VitePort/vite/@vite/client"
wait_for_log i18n "$I18nPid" '[i18n] start watching...'

MIUNO_DEV_PORT=$DevPort MIUNO_BACKEND_PORT=$BackendPort MIUNO_VITE_PORT=$VitePort \
    node "$MIUNO_FRONTEND_DIR/scripts/dev-proxy.mjs" &
ProxyPid=$!

printf '\nMiuno client development is on http://127.0.0.1:%s/\n' "$DevPort"
printf 'version: %s\n' "$MIUNO_VERSION"
printf 'logs: %s/{backend,vite,i18n}.log\n' "$LogDir"
printf 'stop: Ctrl+C\n\n'

wait "$ProxyPid"
