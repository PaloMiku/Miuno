#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Backs up the state of the instance of WSL into a directory of its own.
#
# .DESCRIPTION
# The instance of WSL holds three things that a rebuild cannot make again:
# the database, the binary that is running and the build of the frontend that
# is being served. This script copies the three of them into a directory named
# after the moment of the backup, next to the directories of the earlier
# backups.
#
# The backup of the database is a dump of the custom format of pg_dump, so
# that it is restored with pg_restore and not with psql.
#
# .EXAMPLE
#   bash scripts/wsl-backup.sh
#   bash scripts/wsl-backup.sh /opt/miuno-backup-20261027-200000
set -eu

Config=${MIUNO_WSL_CONFIG:-/etc/miuno/config.yaml}
Root=${MIUNO_WSL_ROOT:-/opt/miuno}
BackupRoot=${MIUNO_WSL_BACKUP_ROOT:-/opt}

Stamp=$(date +%Y%m%d-%H%M%S)
Dir=${1:-"$BackupRoot/miuno-backup-$Stamp"}

mkdir -p "$Dir"

# The settings of the instance are read out of the configuration file, because
# the names of the database and of its user are the ones the operator wrote
# there, and a backup that guesses them is a backup of nothing.
#
# The file is parsed as YAML and not scanned with a pattern, because the file
# holds a `host` under the section of the server and another one under the
# section of the database, and a pattern that takes the first one of them
# takes the address of the server.
#
# yaml_get prints the value of a setting of the configuration file.
#
# The first argument is the path of the setting, with the sections of it
# separated by a dot, and the second is the file to read it out of.
yaml_get() {
    python3 - "$1" "$Config" <<'PY'
import sys
import yaml

path, config = sys.argv[1], sys.argv[2]
with open(config, encoding="utf-8") as handle:
    data = yaml.safe_load(handle) or {}
for key in path.split("."):
    if not isinstance(data, dict) or key not in data:
        sys.exit(0)
    data = data[key]
print(data if data is not None else "")
PY
}

DbHost=$(yaml_get db.host)
DbPort=$(yaml_get db.port)
DbName=$(yaml_get db.db)
DbUser=$(yaml_get db.user)
DbPass=$(yaml_get db.pass)

echo "the database is $DbUser@$DbHost:$DbPort/$DbName"

PGPASSWORD="$DbPass" pg_dump \
    -h "$DbHost" -p "$DbPort" -U "$DbUser" -d "$DbName" \
    -Fc -f "$Dir/misskey_go.dump"

cp -a "$Root/bin/miuno" "$Dir/miuno"
cp -a "$Config" "$Dir/config.yaml"
tar -C "$Root/frontend" -czf "$Dir/frontend-dist.tar.gz" dist

# The backup is checked, because a backup that was cut short is a file that
# looks like a backup.
for f in misskey_go.dump miuno config.yaml frontend-dist.tar.gz; do
    if [ ! -s "$Dir/$f" ]; then
        echo "the backup of $f is not there" >&2
        exit 1
    fi
done

printf 'the backup is in %s\n' "$Dir"
du -sh "$Dir"
