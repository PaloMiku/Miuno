#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Holds the client to the upstream commit the port returns to.
#
# .DESCRIPTION
# The upstream at UPSTREAM_COMMIT in the Makefile is the single behavior
# baseline. The client keeps the packages and the locales of that commit, and
# every file the worktree adds, deletes or changes is a merge the return still
# has to settle. The only allowed difference is the Miuno brand layer, so the
# budget is the size of that layer: a commit may take files out of it and
# lower the budget in the same commit, and may not put files in.
#
# The lineage of the upstream lives on the legacy/frontend branch of this one
# repository, so the check asks git whether the commit is one of its
# ancestors. A tree that is a copy without the history fails.
#
# The comparison covers the worktree, including untracked files, so it sees the
# replacement before it is committed. The build integration under web/ and the
# instance assets of the Go tree are not counted.
#
# .EXAMPLE
#   bash scripts/check-upstream.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

Upstream=$(sed -n 's/^UPSTREAM_COMMIT ?= //p' "$MIUNO_BACKEND_MAKEFILE" | head -1)
if [ -z "$Upstream" ]; then
    printf 'check-upstream: the Makefile names no UPSTREAM_COMMIT\n' >&2
    exit 1
fi

if ! grep -q "$Upstream" "$MIUNO_ROOT/AGENTS.md"; then
    printf 'check-upstream: AGENTS.md does not name the upstream %s\n' "$Upstream" >&2
    exit 1
fi

if ! git -C "$MIUNO_ROOT" rev-parse --verify --quiet \
        "$MIUNO_LEGACY_FRONTEND_REF^{commit}" >/dev/null; then
    printf 'check-upstream: the branch %s is not here\n' \
        "$MIUNO_LEGACY_FRONTEND_REF" >&2
    exit 1
fi

if ! git -C "$MIUNO_ROOT" merge-base --is-ancestor \
        "$Upstream" "$MIUNO_LEGACY_FRONTEND_REF"; then
    printf 'check-upstream: the client lineage does not carry %s\n' "$Upstream" >&2
    exit 1
fi

Report=$(MIUNO_ROOT=$MIUNO_ROOT Upstream=$Upstream python3 - <<'PY'
import hashlib
import os
import stat
import subprocess

root = os.environ['MIUNO_ROOT']
base = os.environ['Upstream']

def upstream_tree(rev, prefix):
    out = subprocess.run(
        ['git', '-C', root, 'ls-tree', '-r', '--full-tree', rev, '--', prefix],
        capture_output=True, text=True, check=True,
    ).stdout
    files = {}
    for line in out.splitlines():
        meta, path = line.split('\t', 1)
        files[path[len(prefix):].lstrip('/')] = meta.split()[2]
    return files

def blob_hash(path):
    info = os.lstat(path)
    if stat.S_ISLNK(info.st_mode):
        data = os.readlink(path).encode()
    else:
        with open(path, 'rb') as handle:
            data = handle.read()
    return hashlib.sha1(b'blob %d\0' % len(data) + data).hexdigest()

def worktree(prefix, upstream):
    out = subprocess.run(
        ['git', '-C', root, 'ls-files', '--cached', '--others', '--exclude-standard', '-z', '--', prefix],
        capture_output=True, check=True,
    ).stdout.decode()
    files = {}
    for path in out.split('\0'):
        if path == '':
            continue
        full = os.path.join(root, path)
        if not os.path.lexists(full):
            continue
        files[path[len(prefix):].lstrip('/')] = blob_hash(full)
    for relative in upstream:
        full = os.path.join(root, prefix, relative)
        if os.path.lexists(full) and relative not in files:
            files[relative] = blob_hash(full)
    return files

def compare(name, upstream_prefix, client_prefix):
    upstream = upstream_tree(base, upstream_prefix)
    client = worktree(client_prefix, upstream)
    added = len(set(client) - set(upstream))
    deleted = len(set(upstream) - set(client))
    changed = sum(1 for path in set(upstream) & set(client) if upstream[path] != client[path])
    return added + deleted + changed, f'  {name}: added {added}, deleted {deleted}, changed {changed}'

packages = [
    'frontend', 'frontend-shared', 'frontend-embed', 'frontend-builder',
    'misskey-js', 'misskey-reversi', 'misskey-bubble-game', 'i18n',
    'icons-subsetter', 'sw', 'shared',
]
total = 0
lines = []
for package in packages:
    count, line = compare(package, f'packages/{package}', f'web/packages/{package}')
    total += count
    lines.append(line)

count, line = compare('meta.json', 'packages/meta.json', 'web/packages/meta.json')
total += count
lines.append(line)

count, line = compare('locales', 'locales', 'web/locales')
total += count
lines.append(line)

print(total)
print('\n'.join(lines))
PY
)

Count=$(printf '%s\n' "$Report" | head -1)
printf '%s\n' "$Report" | sed -n '2,$p'

BudgetFile=$MIUNO_SCRIPTS_DIR/divergence-budget.txt
if [ ! -f "$BudgetFile" ]; then
    printf 'check-upstream: %s is not there\n' "$BudgetFile" >&2
    exit 1
fi
Budget=$(tr -d '[:space:]' < "$BudgetFile")
case $Budget in
    ''|*[!0-9]*)
        printf 'check-upstream: %s is not a number\n' "$BudgetFile" >&2
        exit 1
        ;;
esac

if [ "$Count" -gt "$Budget" ]; then
    printf 'check-upstream: %s client files differ from %s, the budget is %s\n' \
        "$Count" "$Upstream" "$Budget" >&2
    printf '  the return only shrinks: take files back to the baseline, never add them\n' >&2
    exit 1
fi

if [ "$Count" -lt "$Budget" ]; then
    printf 'check-upstream: %s files differ from %s; lower %s to %s in this commit\n' \
        "$Count" "$Upstream" "$BudgetFile" "$Count" >&2
    exit 1
fi

printf 'check-upstream: %s client files differ from %s, the budget is %s\n' \
    "$Count" "$Upstream" "$Budget"
