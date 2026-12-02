#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
set -euo pipefail

Temp=$(mktemp -d)
ValkeyData=/tmp/miuno-valkey

cleanup() {
    /usr/local/bin/valkey-cli -h 127.0.0.1 -p 6379 shutdown nosave >/dev/null 2>&1 || true
    pg_ctlcluster 18 main stop >/dev/null 2>&1 || true
    rm -rf -- "$Temp" "$ValkeyData"
}
trap cleanup EXIT

NodeVersion=$(tr -d '\r\n' < web/.node-version)
case "$(dpkg --print-architecture)" in
    amd64) NodeArch=x64 ;;
    arm64) NodeArch=arm64 ;;
    *)
        printf 'cnb-build: unsupported architecture: %s\n' "$(dpkg --print-architecture)" >&2
        exit 1
        ;;
esac

NodeArchive="node-v${NodeVersion}-linux-${NodeArch}.tar.xz"
curl --retry 3 -fsSL "https://nodejs.org/dist/v${NodeVersion}/${NodeArchive}" \
    -o "$Temp/$NodeArchive"
curl --retry 3 -fsSL "https://nodejs.org/dist/v${NodeVersion}/SHASUMS256.txt" \
    -o "$Temp/SHASUMS256.txt"
awk -v archive="$NodeArchive" '$2 == archive { print; found = 1 } END { exit !found }' \
    "$Temp/SHASUMS256.txt" > "$Temp/node-checksum"
(cd "$Temp" && sha256sum --check node-checksum)
tar -xJf "$Temp/$NodeArchive" -C /usr/local --strip-components=1 --no-same-owner

NodePackageManager=$(node -p "require('./web/package.json').packageManager")
case "$NodePackageManager" in
    pnpm@*) npm install --global "$NodePackageManager" ;;
    *)
        printf 'cnb-build: expected a pinned pnpm packageManager, got %s\n' \
            "$NodePackageManager" >&2
        exit 1
        ;;
esac
pnpm config set store-dir /root/.cache/pnpm/store
(cd web && pnpm install --frozen-lockfile)

SqlcVersion=$(make -s sqlc-version)
go install "github.com/sqlc-dev/sqlc/cmd/sqlc@${SqlcVersion}"
export PATH="$(go env GOPATH)/bin:$PATH"

pg_ctlcluster 18 main start
runuser -u postgres -- psql --no-psqlrc --set ON_ERROR_STOP=1 --dbname postgres \
    --command "ALTER ROLE postgres WITH PASSWORD 'postgres'"
install -d -o valkey -g valkey "$ValkeyData"
runuser -u valkey -- /usr/local/bin/valkey-server \
    --bind 127.0.0.1 --port 6379 --daemonize yes --save '' \
    --appendonly no --dir "$ValkeyData" --pidfile "$ValkeyData/valkey.pid" \
    --logfile "$ValkeyData/valkey.log"

for attempt in {1..60}; do
    if pg_isready --host 127.0.0.1 --port 5432 --username postgres >/dev/null 2>&1 \
        && /usr/local/bin/valkey-cli -h 127.0.0.1 -p 6379 ping 2>/dev/null | grep -qx PONG; then
        break
    fi
    sleep 1
done
pg_isready --host 127.0.0.1 --port 5432 --username postgres
/usr/local/bin/valkey-cli -h 127.0.0.1 -p 6379 ping

export MIUNO_TEST_DATABASE='postgres://postgres:postgres@127.0.0.1:5432/postgres?sslmode=disable'
export MIUNO_TEST_REDIS='127.0.0.1:6379'
bash scripts/dev.sh --db
