#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
set -euo pipefail
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

ROOT="$MIUNO_LOCAL_DIR/devlab"
FRONTEND_SOURCE="${MIUNO_DEVLAB_FRONTEND_SOURCE:-$MIUNO_FRONTEND_DIR}"
FRONTEND_DIR="$ROOT/frontend"
STATE="$ROOT/state"
SECRETS="$ROOT/secrets"
CONFIG="$ROOT/config"
LOGS="$ROOT/logs"
BIN="$ROOT/bin"
MARKER="$ROOT/.miuno-devlab"
APP_PORT=${MIUNO_DEVLAB_APP_PORT:-14000}
PG_PORT=${MIUNO_DEVLAB_PG_PORT:-25432}
REDIS_PORT=${MIUNO_DEVLAB_VALKEY_PORT:-16379}
PPROF_PORT=${MIUNO_DEVLAB_PPROF_PORT:-19464}
VARS_PORT=${MIUNO_DEVLAB_VARS_PORT:-19465}

fail() { printf 'devlab: %s\n' "$*" >&2; exit 1; }
usage() { printf '%s\n' 'Usage: bash scripts/devlab.sh {doctor|up|status|logs|down|reset --yes}' 'Ports are fixed to 127.0.0.1; state is confined to .local/devlab.'; }
pgbin() {
    local name=$1 candidate
    command -v "$name" 2>/dev/null && return 0
    for candidate in /usr/lib/postgresql/*/bin/"$name"; do
        if [[ -x "$candidate" ]]; then printf '%s\n' "$candidate"; return 0; fi
    done
    return 1
}
root_guard() {
    [[ ! -L "$MIUNO_LOCAL_DIR" && ! -L "$ROOT" ]] || fail 'DevLab path contains a symlink'
    [[ "$(cd -- "$MIUNO_LOCAL_DIR" && pwd -P)" == "$MIUNO_ROOT/.local" ]] || fail 'DevLab parent is outside repository .local'
    if [[ -e "$ROOT" ]]; then
        [[ -d "$ROOT" && "$(cd -- "$ROOT" && pwd -P)" == "$MIUNO_ROOT/.local/devlab" ]] || fail 'DevLab root resolves outside its fixed path'
    fi
}
marker_guard() {
    [[ -f "$MARKER" && ! -L "$MARKER" ]] || fail 'DevLab marker missing; refusing access'
    [[ "$(cat -- "$MARKER")" == "miuno-devlab-v1:$ROOT" ]] || fail 'DevLab marker path mismatch'
}
managed_paths_guard() {
    local name path resolved
    for name in state secrets config logs bin storage frontend seed; do
        path="$ROOT/$name"
        [[ ! -L "$path" ]] || fail "managed path is a symlink: $path"
        [[ ! -e "$path" || -d "$path" ]] || fail "managed path is not a directory: $path"
        [[ -d "$path" ]] || continue
        resolved=$(cd -- "$path" && pwd -P) || fail "cannot resolve managed path: $path"
        [[ "$resolved" == "$ROOT/$name" ]] || fail "managed path escapes DevLab: $path"
    done
}
assert_stopped() {
    local pgctl
    if [[ -s "$STATE/postgres/PG_VERSION" && -f "$STATE/postgres/postmaster.pid" ]]; then
        pgctl=$(pgbin pg_ctl) || fail 'pg_ctl is missing; cannot verify the PostgreSQL process'
        if "$pgctl" -D "$STATE/postgres" status >/dev/null 2>&1; then
            fail 'DevLab PostgreSQL is already running; use status or down before up'
        fi
        fail 'PostgreSQL PID file is present but its process is unverifiable; inspect DevLab before up or reset'
    fi
    if [[ -f "$STATE/miuno.pid" ]]; then
        process_pid "$STATE/miuno.pid" "$CONFIG/miuno.yml" >/dev/null && fail 'DevLab Miuno is already running; use status or down before up'
    fi
    if [[ -f "$STATE/valkey.pid" || -f "$STATE/valkey.start" ]]; then
        valkey_owned_pid >/dev/null && fail 'DevLab Valkey is already running; use status or down before up'
    fi
}
private_file_guard() {
    local path=$1
    [[ ! -L "$path" ]] || fail "refusing to use a symlink file: $path"
    [[ ! -e "$path" || -f "$path" ]] || fail "expected a regular file: $path"
}
port_free() {
    python3 - "$1" <<'PY'
import socket, sys
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
try:
    s.bind(('127.0.0.1', int(sys.argv[1])))
except OSError as e:
    print(f'devlab: 127.0.0.1:{sys.argv[1]} unavailable ({e}); no service contacted', file=sys.stderr)
    raise SystemExit(1)
finally:
    s.close()
PY
}
process_pid() {
    local file=$1 marker=$2 pid cmd startfile start expected
    startfile="${file%.pid}.start"
    [[ ! -L "$file" && ! -L "$startfile" ]] || fail "refusing to use a symlink process identity file: $file"
    [[ -f "$file" && -f "$startfile" ]] || return 1
    pid=$(cat -- "$file")
    [[ "$pid" =~ ^[0-9]+$ ]] && kill -0 "$pid" 2>/dev/null || return 1
    [[ -r "/proc/$pid/cmdline" && -r "/proc/$pid/stat" ]] || fail "cannot verify PID $pid; refusing to signal it"
    cmd=$(tr '\0' ' ' <"/proc/$pid/cmdline")
    start=$(awk '{print $22}' "/proc/$pid/stat")
    expected=$(cat -- "$startfile")
    [[ "$cmd" == *"$marker"* && "$start" == "$expected" ]] || fail "PID $pid does not match the recorded DevLab process; refusing to signal it"
    printf '%s\n' "$pid"
}
stop_pidfile() {
    local file=$1 marker=$2 pid i startfile
    startfile="${file%.pid}.start"
    pid=$(process_pid "$file" "$marker") || { rm -f -- "$file" "$startfile"; return; }
    kill -TERM "$pid"
    for i in {1..50}; do
        if ! kill -0 "$pid" 2>/dev/null || [[ "$(awk '{print $22}' "/proc/$pid/stat" 2>/dev/null || true)" != "$(cat "$startfile")" ]]; then rm -f -- "$file" "$startfile"; return; fi
        sleep .1
    done
    fail "PID $pid did not stop; reset was not attempted"
}
frontend_ok() {
    [[ -d "$FRONTEND_SOURCE/built/_frontend_vite_" &&
       -d "$FRONTEND_SOURCE/built/_frontend_embed_vite_" &&
       -d "$FRONTEND_SOURCE/built/_frontend_dist_" &&
       -d "$FRONTEND_SOURCE/built/_sw_dist_" &&
       -d "$FRONTEND_SOURCE/packages/frontend/assets" ]]
}
doctor() {
    local missing=0 name
    printf 'root=%s\nlisten=127.0.0.1 app=%s postgres=%s valkey=%s pprof=127.0.0.1:%s,vars=127.0.0.1:%s\n' "$ROOT" "$APP_PORT" "$PG_PORT" "$REDIS_PORT" "$PPROF_PORT" "$VARS_PORT"
    for name in go python3 curl valkey-server valkey-cli; do
        if command -v "$name" >/dev/null 2>&1; then printf 'PASS %-16s %s\n' "$name" "$(command -v "$name")"; else printf 'MISSING %s\n' "$name"; missing=1; fi
    done
    for name in initdb pg_ctl createdb psql; do
        if pgbin "$name" >/dev/null 2>&1; then printf 'PASS %-16s %s\n' "$name" "$(pgbin "$name")"; else printf 'MISSING %s\n' "$name"; missing=1; fi
    done
    if frontend_ok; then printf 'PASS frontend       %s\n' "$FRONTEND_SOURCE"; else printf 'MISSING frontend   run the pinned web build or set MIUNO_DEVLAB_FRONTEND_SOURCE to its isolated output\n'; missing=1; fi
    command -v k6 >/dev/null 2>&1 && printf 'PASS k6             %s\n' "$(command -v k6)" || printf 'OPTIONAL k6         unavailable\n'
    if command -v valkey-server >/dev/null 2>&1; then valkey-server --version; fi
    if pgbin pg_ctl >/dev/null 2>&1; then "$(pgbin pg_ctl)" --version; fi
    [[ $missing -eq 0 ]] || { printf 'devlab: prerequisites missing; up creates no files and starts no processes\n' >&2; return 1; }
}
start_detached() {
    local log=$1
    shift
    python3 - "$log" "$@" <<'PYTHON'
import subprocess, sys
with open(sys.argv[1], "ab", buffering=0) as log:
    child = subprocess.Popen(sys.argv[2:], stdin=subprocess.DEVNULL, stdout=log,
                            stderr=subprocess.STDOUT, close_fds=True,
                            start_new_session=True)
print(child.pid)
PYTHON
}
write_app_config() {
    python3 - "$ROOT" "$FRONTEND_DIR" "$FRONTEND_SOURCE" "$APP_PORT" "$PG_PORT" "$REDIS_PORT" "$PPROF_PORT" "$VARS_PORT" <<'PY'
import json, pathlib, sys
root, frontend, frontend_source = pathlib.Path(sys.argv[1]), sys.argv[2], pathlib.Path(sys.argv[3])
app_port, pg_port, redis_port, pprof_port, vars_port = sys.argv[4:]
pgpass = (root/'secrets/postgres.pass').read_text().strip()
redispass = (root/'secrets/valkey.pass').read_text().strip()
q = lambda s: json.dumps(str(s))
text = f'''url: http://127.0.0.1:{app_port}
host: localhost
listen: 127.0.0.1
port: {app_port}
db:
  host: 127.0.0.1
  port: {pg_port}
  db: miuno_devlab
  user: miuno
  pass: {q(pgpass)}
redis:
  host: 127.0.0.1
  port: {redis_port}
  pass: {q(redispass)}
  prefix: {q("miuno-devlab:")}
drive:
  folder: {q(str(root/'storage'))}
frontend:
  dir: {q(frontend)}
  emojiDir: {q(str(frontend_source/"packages/frontend/node_modules/@misskey-dev/emoji-assets/built"))}
profile:
  addr: 127.0.0.1:{pprof_port}
  varsAddr: 127.0.0.1:{vars_port}
'''
p=root/'config/miuno.yml'; p.write_text(text); p.chmod(0o600)
PY
}
UP_ACTIVE=0
UP_COMPLETE=0
up_failure_cleanup() {
    local rc=$1 pgctl
    [[ "$UP_ACTIVE" == 1 && "$UP_COMPLETE" == 0 && "$rc" != 0 ]] || return 0
    set +e
    stop_pidfile "$STATE/miuno.pid" "$CONFIG/miuno.yml" >/dev/null 2>&1 || true
    stop_valkey >/dev/null 2>&1 || true
    pgctl=$(pgbin pg_ctl 2>/dev/null || true)
    if [[ -n "$pgctl" && -s "$STATE/postgres/PG_VERSION" ]] && "$pgctl" -D "$STATE/postgres" status >/dev/null 2>&1; then
        "$pgctl" -D "$STATE/postgres" -m fast -w stop >/dev/null 2>&1 || true
    fi
}
up() {
    root_guard
    doctor
    for name in "$APP_PORT" "$PG_PORT" "$REDIS_PORT" "$PPROF_PORT" "$VARS_PORT"; do port_free "$name"; done
    if [[ -e "$ROOT" ]]; then
        marker_guard
    else
        mkdir -m 700 -- "$ROOT"
        printf 'miuno-devlab-v1:%s' "$ROOT" >"$MARKER"
        chmod 600 "$MARKER"
    fi
    managed_paths_guard
    assert_stopped
    trap 'up_failure_cleanup $?' EXIT
    UP_ACTIVE=1
    mkdir -p "$STATE" "$SECRETS" "$CONFIG" "$LOGS" "$BIN" "$ROOT/storage"
    chmod 700 "$ROOT" "$STATE" "$SECRETS" "$CONFIG" "$LOGS" "$BIN"
    FRONTEND="$FRONTEND_SOURCE" bash "$MIUNO_SCRIPTS_DIR/frontend-assets.sh" --dir "$FRONTEND_DIR" --no-config
    private_file_guard "$SECRETS/postgres.pass"
    private_file_guard "$SECRETS/valkey.pass"
    [[ -f "$SECRETS/postgres.pass" ]] || { (umask 077; python3 -c 'import secrets; print(secrets.token_hex(24))' >"$SECRETS/postgres.pass"); }
    [[ -f "$SECRETS/valkey.pass" ]] || { (umask 077; python3 -c 'import secrets; print(secrets.token_hex(24))' >"$SECRETS/valkey.pass"); }
    chmod 600 "$SECRETS/postgres.pass" "$SECRETS/valkey.pass"
    local pgpass initdb pgctl createdb proc_start redis_ready i
    if [[ -e "$STATE/postgres" ]]; then
        [[ ! -L "$STATE/postgres" && -d "$STATE/postgres" ]] || fail 'PostgreSQL data path is not a managed directory'
        [[ "$(cd -- "$STATE/postgres" && pwd -P)" == "$STATE/postgres" ]] || fail 'PostgreSQL data path resolves outside DevLab'
    fi
    pgpass=$(cat "$SECRETS/postgres.pass")
    initdb=$(pgbin initdb); pgctl=$(pgbin pg_ctl); createdb=$(pgbin createdb)
    if [[ ! -s "$STATE/postgres/PG_VERSION" ]]; then
        mkdir -p "$STATE/postgres"
        private_file_guard "$SECRETS/initdb.pass"
        (umask 077; printf '%s\n' "$pgpass" >"$SECRETS/initdb.pass")
        "$initdb" -D "$STATE/postgres" -U miuno --pwfile="$SECRETS/initdb.pass" --auth-local=trust --auth-host=scram-sha-256 --encoding=UTF8 --no-locale >"$LOGS/initdb.log" 2>&1 || fail "initdb failed; inspect $LOGS/initdb.log"
        rm -f -- "$SECRETS/initdb.pass"
    fi
    mkdir -p "$STATE/postgres/socket"
    private_file_guard "$LOGS/postgres.log"
    "$pgctl" -D "$STATE/postgres" -l "$LOGS/postgres.log" -o "-h 127.0.0.1 -p $PG_PORT -c listen_addresses=127.0.0.1 -c unix_socket_directories=$STATE/postgres/socket" -w start >/dev/null || fail "PostgreSQL failed; inspect $LOGS/postgres.log"
    "$pgctl" -D "$STATE/postgres" status >/dev/null 2>&1 || fail 'the PostgreSQL process for the DevLab data directory is not running'
    local server_data_dir
    server_data_dir=$(PGPASSWORD="$pgpass" "$(pgbin psql)" -h 127.0.0.1 -p $PG_PORT -U miuno -d postgres -Atqc 'SHOW data_directory') || fail 'the DevLab PostgreSQL health query failed'
    [[ "$(cd -- "$server_data_dir" && pwd -P)" == "$STATE/postgres" ]] || fail 'the PostgreSQL endpoint does not own the DevLab data directory'
    if ! PGPASSWORD="$pgpass" "$(pgbin psql)" -h 127.0.0.1 -p $PG_PORT -U miuno -d postgres -Atqc "SELECT 1 FROM pg_database WHERE datname='miuno_devlab'" | grep -qx 1; then
        PGPASSWORD="$pgpass" "$createdb" -h 127.0.0.1 -p $PG_PORT -U miuno miuno_devlab
    fi
    private_file_guard "$CONFIG/valkey.conf"
    private_file_guard "$LOGS/valkey.log"
    cat >"$CONFIG/valkey.conf" <<VALKEYCFG
bind 127.0.0.1
protected-mode yes
port $REDIS_PORT
requirepass $(cat "$SECRETS/valkey.pass")
daemonize no
pidfile $STATE/valkey.pid
dir $STATE
logfile $LOGS/valkey.log
appendonly yes
appenddirname appendonlydir
VALKEYCFG
    chmod 600 "$CONFIG/valkey.conf"
    private_file_guard "$STATE/valkey.pid"
    private_file_guard "$STATE/valkey.start"
    start_detached "$LOGS/valkey.log" valkey-server "$CONFIG/valkey.conf" --daemonize no >"$STATE/valkey.pid"
    chmod 600 "$STATE/valkey.pid"
    proc_start=''
    for i in {1..50}; do
        if kill -0 "$(cat "$STATE/valkey.pid")" 2>/dev/null && [[ -r "/proc/$(cat "$STATE/valkey.pid")/stat" ]]; then
            proc_start=$(awk '{print $22}' "/proc/$(cat "$STATE/valkey.pid")/stat")
            [[ -n "$proc_start" ]] && break
        fi
        sleep .1
    done
    [[ -n "$proc_start" ]] || fail 'Valkey process did not start'
    printf '%s\n' "$proc_start" >"$STATE/valkey.start"
    chmod 600 "$STATE/valkey.start"
    local redis_ready=0
    for i in {1..50}; do
        valkey_owned_pid >/dev/null || break
        if REDISCLI_AUTH="$(cat "$SECRETS/valkey.pass")" valkey-cli -h 127.0.0.1 -p $REDIS_PORT ping 2>/dev/null | grep -qx PONG; then redis_ready=1; break; fi
        kill -0 "$(cat "$STATE/valkey.pid")" 2>/dev/null || break
        sleep .1
    done
    [[ "$redis_ready" -eq 1 ]] || fail "Valkey failed; inspect $LOGS/valkey.log"
    write_app_config
    go build -o "$BIN/miuno" ./cmd/miuno
    private_file_guard "$LOGS/migrate.log"
    private_file_guard "$LOGS/miuno.log"
    "$BIN/miuno" --config "$CONFIG/miuno.yml" --migrate-only >"$LOGS/migrate.log" 2>&1 || fail "schema initialization failed; inspect $LOGS/migrate.log"
    private_file_guard "$STATE/miuno.pid"
    private_file_guard "$STATE/miuno.start"
    start_detached "$LOGS/miuno.log" "$BIN/miuno" --config "$CONFIG/miuno.yml" >"$STATE/miuno.pid"
    chmod 600 "$STATE/miuno.pid"
    local app_pid app_start
    app_pid=$(cat "$STATE/miuno.pid")
    app_start=''
    for i in {1..50}; do
        if kill -0 "$app_pid" 2>/dev/null && [[ -r "/proc/$app_pid/stat" ]]; then
            app_start=$(awk '{print $22}' "/proc/$app_pid/stat")
            [[ -n "$app_start" ]] && break
        fi
        sleep .1
    done
    [[ -n "$app_start" ]] || fail 'Miuno process did not start'
    printf '%s\n' "$app_start" >"$STATE/miuno.start"
    chmod 600 "$STATE/miuno.start"
    local i
    for i in {1..60}; do
        process_pid "$STATE/miuno.pid" "$CONFIG/miuno.yml" >/dev/null || break
        if curl --fail --silent http://127.0.0.1:${APP_PORT}/readyz >/dev/null; then
            printf 'devlab: ready http://127.0.0.1:%s\n' "$APP_PORT"
            UP_COMPLETE=1
            return
        fi
        sleep 1
    done
    fail "Miuno readiness failed; inspect $LOGS/miuno.log"
}
valkey_owned_pid() {
    local pid exe expected start
    [[ ! -L "$STATE/valkey.pid" && ! -L "$STATE/valkey.start" ]] || fail 'Valkey identity files must not be symlinks'
    [[ -f "$STATE/valkey.pid" && -f "$STATE/valkey.start" ]] || return 1
    pid=$(cat "$STATE/valkey.pid")
    [[ "$pid" =~ ^[0-9]+$ ]] && kill -0 "$pid" 2>/dev/null || return 1
    [[ -r "/proc/$pid/stat" && -e "/proc/$pid/exe" ]] || fail "cannot verify Valkey PID $pid"
    exe=$(readlink -f "/proc/$pid/exe")
    expected=$(readlink -f "$(command -v valkey-server)")
    start=$(awk '{print $22}' "/proc/$pid/stat")
    [[ "$exe" == "$expected" && "$start" == "$(cat "$STATE/valkey.start")" ]] || fail "Valkey PID $pid is not the process started by DevLab"
    printf '%s\n' "$pid"
}
stop_valkey() {
    local pid i
    pid=$(valkey_owned_pid) || { rm -f -- "$STATE/valkey.pid" "$STATE/valkey.start"; return; }
    kill -TERM "$pid"
    for i in {1..50}; do
        if ! kill -0 "$pid" 2>/dev/null || [[ "$(awk '{print $22}' "/proc/$pid/stat" 2>/dev/null || true)" != "$(cat "$STATE/valkey.start")" ]]; then
            rm -f -- "$STATE/valkey.pid" "$STATE/valkey.start"
            return
        fi
        sleep .1
    done
    fail "Valkey PID $pid did not stop; reset was not attempted"
}
seed() {
    local size=${1:-} pgctl pgpass dsnfile manifest
    root_guard; marker_guard; managed_paths_guard
    case "$size" in small|medium|large) ;; *) fail 'seed expects small, medium or large' ;; esac
    pgctl=$(pgbin pg_ctl) || fail 'pg_ctl is missing'
    [[ -s "$STATE/postgres/PG_VERSION" ]] && "$pgctl" -D "$STATE/postgres" status >/dev/null 2>&1 || fail 'DevLab PostgreSQL is not running'
    pgpass=$(cat "$SECRETS/postgres.pass")
    local actual_dir
    actual_dir=$(PGPASSWORD="$pgpass" "$(pgbin psql)" -h 127.0.0.1 -p $PG_PORT -U miuno -d postgres -Atqc 'SHOW data_directory') || fail 'PostgreSQL health query failed'
    [[ "$(cd -- "$actual_dir" && pwd -P)" == "$STATE/postgres" ]] || fail 'PostgreSQL endpoint does not own the DevLab data directory'
    mkdir -m 700 -p "$ROOT/seed"
    dsnfile="$SECRETS/perfseed.dsn"
    manifest="$ROOT/seed/$size.json"
    private_file_guard "$dsnfile"
    private_file_guard "$manifest"
    dsn="postgres://miuno:${pgpass}@127.0.0.1:${PG_PORT}/miuno_devlab?sslmode=disable"
    (umask 077; printf '%s\n' "$dsn" >"$dsnfile")
    chmod 600 "$dsnfile"
    if ! go run ./tools/perfseed -preset "$size" -dsn-file "$dsnfile" -storage "$ROOT/storage" -manifest "$manifest" -redact-tokens >"$LOGS/seed-$size.log" 2>&1; then
        fail "seeding failed; inspect $LOGS/seed-$size.log"
    fi
    chmod 600 "$manifest" "$LOGS/seed-$size.log"
    cat "$LOGS/seed-$size.log"
}
test_smoke() {
    root_guard; marker_guard; managed_paths_guard
    process_pid "$STATE/miuno.pid" "$CONFIG/miuno.yml" >/dev/null || fail 'the owned Miuno process is not running'
    curl --fail --silent http://127.0.0.1:${APP_PORT}/readyz >/dev/null || fail 'the owned Miuno instance is not ready'
    python3 "$MIUNO_SCRIPTS_DIR/devlab-smoke.py"
}

status() {
    root_guard
    [[ -e "$ROOT" ]] || { printf 'devlab: not initialized\n'; return; }; marker_guard; managed_paths_guard
    if [[ -s "$STATE/postgres/PG_VERSION" ]] && pgbin pg_ctl >/dev/null 2>&1 && "$(pgbin pg_ctl)" -D "$STATE/postgres" status >/dev/null 2>&1; then printf 'PostgreSQL: running (owned data dir)\n'; else printf 'PostgreSQL: stopped\n'; fi
    if pid=$(valkey_owned_pid 2>/dev/null); then printf 'Valkey: PID %s\n' "$pid"; else printf 'Valkey: stopped\n'; fi
    if pid=$(process_pid "$STATE/miuno.pid" "$CONFIG/miuno.yml" 2>/dev/null); then
        printf 'Miuno: PID %s\n' "$pid"
        curl --fail --silent http://127.0.0.1:${APP_PORT}/readyz >/dev/null 2>&1 && printf 'Readiness: PASS\n' || printf 'Readiness: not ready\n'
    else
        printf 'Miuno: stopped\nReadiness: not checked (no owned process)\n'
    fi
}
down() {
    root_guard; [[ -e "$ROOT" ]] || { printf 'devlab: not initialized\n'; return; }; marker_guard; managed_paths_guard
    stop_pidfile "$STATE/miuno.pid" "$CONFIG/miuno.yml"
    if [[ -s "$STATE/postgres/PG_VERSION" ]]; then
        local pgctl
        pgctl=$(pgbin pg_ctl) || fail 'pg_ctl is missing; refusing to clean a PostgreSQL data directory'
        if [[ -f "$STATE/postgres/postmaster.pid" ]]; then
            "$pgctl" -D "$STATE/postgres" status >/dev/null 2>&1 || fail 'PostgreSQL PID file exists but process is unverifiable; refusing cleanup'
            "$pgctl" -D "$STATE/postgres" -m fast -w stop >/dev/null || fail 'PostgreSQL did not stop; refusing cleanup'
        fi
    fi
    if [[ -f "$CONFIG/valkey.conf" ]]; then stop_valkey; fi
    printf 'devlab: stopped owned processes\n'
}
reset() {
    [[ "${1:-}" == --yes ]] || fail 'reset requires reset --yes'
    root_guard; marker_guard; managed_paths_guard; down
    local name path resolved
    for name in state secrets config logs bin storage frontend seed; do
        path="$ROOT/$name"; [[ -e "$path" ]] || continue
        [[ ! -L "$path" ]] || fail "refusing to remove symlink $path"
        resolved=$(cd -- "$path" 2>/dev/null && pwd -P) || fail "cannot resolve $path"
        [[ "$resolved" == "$ROOT/$name" ]] || fail "managed path escapes DevLab: $path"
        rm -rf -- "$resolved"
    done
    printf 'devlab: managed state removed; marker retained at %s\n' "$MARKER"
}
logs() {
    marker_guard; managed_paths_guard
    local file found=0
    for file in "$LOGS"/*.log; do
        [[ -f "$file" ]] || continue
        [[ ! -L "$file" ]] || fail "refusing to read symlink log $file"
        found=1; printf '\n== %s ==\n' "${file##*/}"; tail -n 100 "$file"
    done
    [[ $found -eq 1 ]] || printf 'devlab: no logs\n'
}
case "${1:-}" in
    doctor) doctor ;;
    up) up ;;
    status) status ;;
    logs) root_guard; [[ -e "$ROOT" ]] || fail 'not initialized'; logs ;;
    down) down ;;
    reset) shift; reset "$@" ;;
    seed) shift; seed "$@" ;;
    test) shift; test_smoke "$@" ;;
    -h|--help|help|'') usage ;;
    *) usage >&2; exit 2 ;;
esac
