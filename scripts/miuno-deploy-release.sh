#!/bin/bash
# miuno-deploy-release deploys one miuno-release.tar.gz on the server.
#
# The contract of the package is the one scripts/release.sh
# produces: bin/miuno, frontend/{vite,embed_vite,dist,sw,client} and an
# optional emoji/. The script validates the package, unpacks it into a
# directory of its own under $RELEASES, points the symlinks of the running
# layout at it, restarts the service and waits for the health check. When the
# health check does not pass, the symlinks go back to the release that was
# current before, and the service starts again: a rollback that re-reads the
# release of the disk, and builds nothing.
#
# Every release stays on the disk, and the last $KEEP of them are kept, so a
# rollback after a deploy that reported success is a switch of a symlink and
# no rebuild.
#
# The paths are overridable through the environment so that a rehearsal can
# run against a sandbox of directories and never touch the running instance:
#   APP DATA RELEASES FRONTEND_LINK EMOJI_LINK BIN_LINK SERVICE HEALTH_URL
#   DO_RESTART CONFIG CHECK_DATABASE
set -euo pipefail

DEFAULT_TARBALL=/data/miuno/artifacts/work/miuno-release.tar.gz
ACTION=deploy
TARBALL=""
case "${1:-}" in
    rollback | list | status)
        ACTION=$1
        ;;
    "")
        TARBALL=$DEFAULT_TARBALL
        ;;
    *)
        TARBALL=$1
        ;;
esac

APP="${APP:-/opt/miuno}"
DATA="${DATA:-/data/miuno}"
RELEASES="${RELEASES:-$DATA/releases}"
FRONTEND_LINK="${FRONTEND_LINK:-$DATA/frontend}"
EMOJI_LINK="${EMOJI_LINK:-$DATA/emoji}"
BIN_LINK="${BIN_LINK:-$APP/bin/miuno}"
SERVICE="${SERVICE:-miuno}"
HEALTH_URL="${HEALTH_URL:-http://127.0.0.1:3000/healthz}"
DO_RESTART="${DO_RESTART:-1}"
CONFIG="${CONFIG:-/etc/miuno/config.yaml}"
CHECK_DATABASE="${CHECK_DATABASE:-1}"
KEEP="${KEEP:-3}"
LOG="${LOG:-/var/log/miuno-deploy.log}"

if [ -w "$(dirname "$LOG")" ]; then
    exec >>"$LOG" 2>&1
fi
ts() { date -Is; }
log() { echo "[$(ts)] $*"; }
fail() { log "ERROR: $*"; exit 1; }

# restart runs the restart of the service, or prints the command in a
# rehearsal where DO_RESTART is 0.
restart() {
    if [ "$DO_RESTART" = "1" ]; then
        systemctl "$@" || true
    else
        log "rehearsal: systemctl $* (not run)"
    fi
}

# swap_link points LINK at TARGET through one rename, so a reader of the old
# link holds the old release to the end of its read.
swap_link() {
    local link=$1 target=$2
    rm -rf "$link.new"
    ln -s "$target" "$link.new"
    mv -T "$link.new" "$link"
}

# release_of_link prints the release directory that LINK resolves to, and
# nothing when LINK is a directory of its own or is not there.
release_of_link() {
    local link=$1 resolved
    [ -e "$link" ] || return 0
    resolved=$(readlink -f "$link") || return 0
    case "$resolved" in
        "$RELEASES"/*) echo "${resolved#$RELEASES/}" | cut -d/ -f1 ;;
    esac
}

# adopt moves a real directory or file into the releases of the past, so the
# layout of the link can start from an installation that used real paths.
adopt() {
    local path=$1 kind=$2
    if [ -L "$path" ] || [ ! -e "$path" ]; then
        return 0
    fi
    local id="legacy-$(date +%Y%m%d-%H%M%S)"
    mkdir -p "$RELEASES/$id/$(dirname "$kind")"
    mv "$path" "$RELEASES/$id/$kind"
    log "adopted the $kind of the old layout into $RELEASES/$id/$kind"
}

wait_health() {
    local i
    for i in $(seq 1 60); do
        if curl -fsS --max-time 2 "$HEALTH_URL" >/dev/null 2>&1; then
            return 0
        fi
        sleep 1
    done
    return 1
}

release_version() {
    "$1" version 2>/dev/null || echo unknown
}

cmd_status() {
    log "service=$SERVICE bin=$BIN_LINK frontend=$FRONTEND_LINK"
    log "current release: $(release_of_link "$FRONTEND_LINK")"
    ls -1 "$RELEASES" 2>/dev/null || true
}

cmd_list() {
    ls -1 "$RELEASES" 2>/dev/null || true
}

# cmd_rollback points the links at the release before the current one, and
# restarts the service. The release that the rollback leaves is not deleted
# by the prune of the rollback itself, so a second rollback walks back and
# forward.
cmd_rollback() {
    local current previous
    current=$(release_of_link "$FRONTEND_LINK")
    [ -n "$current" ] || fail "the frontend is not a link into $RELEASES; there is nothing to walk back to"
    previous=$(ls -1 "$RELEASES" | grep -v '^legacy-' | grep -v '^\.staging' | tac | grep -A1 -x "$current" | sed -n 2p)
    [ -n "$previous" ] || fail "there is no release before $current"
    log "rollback from $current to $previous"
    restart stop "$SERVICE"
    swap_link "$FRONTEND_LINK" "$RELEASES/$previous/frontend"
    swap_link "$BIN_LINK" "$RELEASES/$previous/bin/miuno"
    restart start "$SERVICE"
    if ! wait_health; then
        log "ERROR: the service is not healthy after the rollback to $previous"
        exit 1
    fi
    log "rollback ok: $previous is current"
}

cmd_deploy() {
    [ -f "$TARBALL" ] || fail "tarball not found: $TARBALL"

    # The package is read before one byte of the running layout moves.
    if tar -tzf "$TARBALL" | grep -qE '^/|(^|/)\.\.(/|$)'; then fail "unsafe paths in tarball"; fi
    if tar -tvzf "$TARBALL" | grep -q '^l'; then fail "symlinks are not allowed in artifact"; fi

    mkdir -p "$RELEASES"
    local staging="$RELEASES/.staging.$$"
    rm -rf "$staging"
    mkdir -p "$staging"
    tar -xzf "$TARBALL" -C "$staging" --no-same-owner --no-same-permissions

    [ -f "$staging/bin/miuno" ] || fail "bin/miuno missing"
    local f
    for f in frontend/vite/manifest.json frontend/vite/loader/boot.js; do
        [ -f "$staging/$f" ] || fail "$f missing"
    done
    for d in frontend/vite frontend/embed_vite frontend/dist frontend/sw frontend/client; do
        [ -d "$staging/$d" ] || fail "$d missing"
    done
    if command -v file >/dev/null; then
        file "$staging/bin/miuno" | grep -q 'ELF 64-bit.*x86-64' || fail "binary is not linux amd64 ELF"
    fi
    # The binary of the package is run on the machine before the switch, so a
    # binary that cannot start here fails here.
    local version
    version=$(release_version "$staging/bin/miuno")
    log "package holds version $version"

    # The new binary checks the database before anything of the running
    # instance moves. A database below the minimum supported version fails
    # here, while the old release is still serving, instead of failing after
    # the service stops.
    if [ "$CHECK_DATABASE" = "1" ]; then
        [ -f "$CONFIG" ] || fail "configuration not found: $CONFIG (set CONFIG or CHECK_DATABASE=0)"
        log "checking the database migration history with $CONFIG"
        "$staging/bin/miuno" -check-migrations -config "$CONFIG" ||
            fail "the database migration history cannot be upgraded by this release; nothing was switched"
    fi

    local id
    id="$(date +%Y%m%d-%H%M%S)-$(echo "$version" | tr -c 'A-Za-z0-9._-' '-')"
    id="$(echo "$id" | cut -c1-80)"
    mv "$staging" "$RELEASES/$id"
    chown -R root:root "$RELEASES/$id"
    chmod -R u=rwX,go=rX "$RELEASES/$id"
    log "release $id is on the disk"

    local previous
    previous=$(release_of_link "$FRONTEND_LINK")
    log "current release before the switch: ${previous:-none}"

    adopt "$FRONTEND_LINK" frontend
    adopt "$BIN_LINK" bin/miuno

    restart stop "$SERVICE"
    swap_link "$FRONTEND_LINK" "$RELEASES/$id/frontend"
    swap_link "$BIN_LINK" "$RELEASES/$id/bin/miuno"
    if [ -d "$RELEASES/$id/emoji/fluent-emoji" ] && [ -d "$RELEASES/$id/emoji/twemoji" ]; then
        adopt "$EMOJI_LINK" emoji
        swap_link "$EMOJI_LINK" "$RELEASES/$id/emoji"
    fi
    restart start "$SERVICE"

    if ! wait_health; then
        log "the service is not healthy on $id; rolling back"
        restart stop "$SERVICE"
        if [ -n "$previous" ] && [ -d "$RELEASES/$previous/frontend" ]; then
            swap_link "$FRONTEND_LINK" "$RELEASES/$previous/frontend"
            swap_link "$BIN_LINK" "$RELEASES/$previous/bin/miuno"
            log "the links point at $previous again"
        fi
        restart start "$SERVICE"
        fail "deploy of $id failed; the previous release is current"
    fi

    # The releases of the past stay on the disk for the rollback; only the
    # ones beyond the newest $KEEP are removed, and the release before this
    # one is always kept.
    local keep_current=$id keep_prev=$previous
    ls -1 "$RELEASES" | grep -v '^legacy-' | grep -v '^\.staging' | tac | tail -n +$((KEEP + 1)) | while read -r old; do
        [ "$old" = "$keep_current" ] && continue
        [ "$old" = "$keep_prev" ] && continue
        log "pruning old release $old"
        rm -rf "$RELEASES/$old"
    done

    log "deploy ok: $id is current, $previous is kept for the rollback"
}

case "$ACTION" in
    deploy)   cmd_deploy ;;
    rollback) cmd_rollback ;;
    list)     cmd_list ;;
    status)   cmd_status ;;
    *)        fail "unknown action: $ACTION (deploy | rollback | list | status)" ;;
esac
