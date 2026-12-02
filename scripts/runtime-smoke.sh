#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# Exercise a native distribution binary against PostgreSQL and Valkey, then
# wait for its HTTP health endpoint using the staged production Web assets.
set -euo pipefail

# shellcheck source=_layout.sh
. "$(dirname -- "$0")/_layout.sh"

if [ $# -ne 1 ]; then
	printf 'usage: bash scripts/runtime-smoke.sh /path/to/miuno-binary\n' >&2
	exit 2
fi
Binary=$1
Version=${MIUNO_VERSION:-}
Arch=${MIUNO_ARCH:-}
FrontendAssets=${MIUNO_FRONTEND_ASSETS:-}
if [ ! -x "$Binary" ] || [ -z "$Version" ] || [ -z "$Arch" ] || [ ! -d "$FrontendAssets" ]; then
	printf 'runtime smoke needs an executable, MIUNO_VERSION, MIUNO_ARCH and MIUNO_FRONTEND_ASSETS\n' >&2
	exit 2
fi

Temp=$(mktemp -d "${TMPDIR:-/tmp}/miuno-runtime-smoke.XXXXXXXX")
ServerPid=''
cleanup() {
	if [ -n "$ServerPid" ]; then
		kill "$ServerPid" 2>/dev/null || true
		wait "$ServerPid" 2>/dev/null || true
	fi
	rm -rf -- "$Temp"
}
trap cleanup EXIT INT TERM

Config="$Temp/config.yaml"
sed \
	-e 's|^url: https://miuno.example$|url: http://127.0.0.1:3000|' \
	-e 's|^  host: postgres.example$|  host: 127.0.0.1|' \
	-e "s|^  pass: CHANGE_ME$|  pass: ${MIUNO_SMOKE_DB_PASS:-miuno-ci-only}|" \
	-e 's|^  host: redis.example$|  host: 127.0.0.1|' \
	-e "s|^  folder: ./files/$|  folder: $Temp/files|" \
	-e "s|^  dir: /opt/miuno/frontend$|  dir: $FrontendAssets|" \
	"$MIUNO_ROOT/distribution/config.example.yaml" > "$Config"

printf '== linux/%s database migration ==\n' "$Arch"
"$Binary" --config "$Config" --migrate-only

Log="$Temp/miuno.log"
printf '== linux/%s HTTP startup ==\n' "$Arch"
"$Binary" --config "$Config" > "$Log" 2>&1 &
ServerPid=$!
Healthy=0
for attempt in $(seq 1 45); do
	if curl --fail --silent http://127.0.0.1:3000/healthz >/dev/null; then
		Healthy=1
		break
	fi
	if ! kill -0 "$ServerPid" 2>/dev/null; then
		cat "$Log" >&2
		exit 1
	fi
	sleep 1
done
if [ "$Healthy" -ne 1 ]; then
	cat "$Log" >&2
	exit 1
fi

printf 'PASS linux/%s migration and HTTP health\n' "$Arch"

