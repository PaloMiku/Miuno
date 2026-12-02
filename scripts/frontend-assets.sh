#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Copies the build of the frontend into the directory that the backend serves.
#
# .DESCRIPTION
# The client lives in web/ of this repository, so that the port stays a
# program of Go alone. The build of the client is copied into the directory
# that the setting `frontend.dir` of the configuration names, in the layout
# that the backend reads:
#
#     <Dir>/vite/       the build of the frontend
#     <Dir>/embed_vite/ the build of the embedded frontend
#     <Dir>/dist/       the build that the service worker reads
#     <Dir>/sw/         the build of the service worker
#     <Dir>/client/     the files that the frontend carries with it
#
# The emoji are not copied. They are far too many and far too big, so the
# instance reads them out of the directory that the setting `frontend.emojiDir`
# names, which is the directory of the assets of the emoji of the frontend
# repository.
#
# The build of the frontend is not committed. The setting `frontend.dir` names
# the directory, and the directory is inside of the tree that the .gitignore of
# the repository ignores.
#
# The copy is checked after it is made, because a copy that was cut short
# leaves an instance that serves a frontend of half a build, and the browser of
# the user sees a blank page without saying why.
#
# The paths of the build and of the emoji are written into the configuration
# file of the instance, because the operator has to name them there and a path
# that is printed on the screen is a path that is typed wrong.
#
# .EXAMPLE
#   bash scripts/frontend-assets.sh
#   bash scripts/frontend-assets.sh --no-config
#   bash scripts/frontend-assets.sh --dir /srv/miuno/frontend
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"
RepoRoot=$MIUNO_BACKEND_DIR
Frontend=${FRONTEND:-}
Dir=''
ConfigPath=$RepoRoot/.config.yaml
WriteConfig=1

usage() {
    sed -n '4,42p' "$0" | sed 's/^# \{0,1\}//'
}

while [ $# -gt 0 ]; do
    case $1 in
        --frontend)
            [ $# -ge 2 ] || { printf '%s\n' '--frontend needs a path' >&2; exit 2; }
            Frontend=$2
            shift 2
            ;;
        --dir)
            [ $# -ge 2 ] || { printf '%s\n' '--dir needs a path' >&2; exit 2; }
            Dir=$2
            shift 2
            ;;
        --config)
            [ $# -ge 2 ] || { printf '%s\n' '--config needs a path' >&2; exit 2; }
            ConfigPath=$2
            shift 2
            ;;
        --no-config)
            WriteConfig=0
            shift
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        *)
            printf 'unknown argument: %s\n' "$1" >&2
            exit 2
            ;;
    esac
done

# find_frontend names the client of the workspace. The client lives in web/
# of this repository, so the layout is the answer.
find_frontend() {
    printf '%s\n' "$MIUNO_FRONTEND_DIR"
}

if [ -z "$Frontend" ]; then
    Frontend=$(find_frontend "$RepoRoot")
fi

if [ -z "$Dir" ]; then
    Dir=$RepoRoot/frontend/dist
fi

if [ ! -d "$Frontend" ]; then
    printf 'the repository of the frontend is not there: %s\n' "$Frontend" >&2
    exit 1
fi

Built=$Frontend/built

# The trees of the build of the frontend, named as the backend serves them, so
# that the operator reads the same names in the log of the instance and in the
# folder of the build.
Trees='_frontend_vite_:vite _frontend_embed_vite_:embed_vite _frontend_dist_:dist _sw_dist_:sw'

mkdir -p "$Dir"

for pair in $Trees; do
    from=$Built/${pair%%:*}
    to=$Dir/${pair##*:}
    if [ ! -d "$from" ]; then
        printf 'warning: the build of the frontend is not there: %s\n' "$from" >&2
        continue
    fi
    rm -rf -- "$to"
    cp -a -- "$from" "$to"
    printf 'copied %s -> %s\n' "$from" "$to"
done

# The files that the frontend carries with it.
Client=$Frontend/packages/frontend/assets
if [ -d "$Client" ]; then
    rm -rf -- "$Dir/client"
    cp -a -- "$Client" "$Dir/client"
    printf 'copied %s -> %s\n' "$Client" "$Dir/client"
else
    printf 'warning: the files of the frontend are not there: %s\n' "$Client" >&2
fi

# The assets of the emoji are read out of the repository of the frontend
# itself, because they are far too big to be copied around.
#
# The package manager of the frontend puts the package of the assets of the
# emoji inside of its own store, and it names the copy inside of the store
# after the version of the package. The copy that is linked from the packages
# of the frontend is therefore not the only place that holds it, and a store
# that holds the package and no link to it leaves the instance without the
# pictures of the emoji. The store is searched last.
Emoji=''
for candidate in \
    "$Frontend/node_modules/@misskey-dev/emoji-assets/built" \
    "$Frontend/packages/frontend/node_modules/@misskey-dev/emoji-assets/built"; do
    if [ -d "$candidate" ]; then
        Emoji=$candidate
        break
    fi
done

if [ -z "$Emoji" ] && [ -d "$Frontend/node_modules/.pnpm" ]; then
    while IFS= read -r store; do
        candidate=$store/node_modules/@misskey-dev/emoji-assets/built
        if [ -d "$candidate" ]; then
            Emoji=$candidate
            break
        fi
    done <<EOF
$(find "$Frontend/node_modules/.pnpm" -maxdepth 1 -type d -name '@misskey-dev+emoji-assets@*' | sort -r)
EOF
fi

if [ -n "$Emoji" ]; then
    printf 'the pictures of the emoji are read out of %s\n' "$Emoji"
else
    printf '%s\n' 'warning: the pictures of the emoji are not there, the instance will serve no emoji' >&2
fi

# The copy is checked, because a copy that was cut short leaves an instance
# that serves a frontend of half a build.
#
# The manifest of the build is the file that names the files of the build, and
# the upstream backend reads it to know the files of the build
# (packages/backend/src/server/web/HtmlTemplateService.ts). A build without it
# is not a build. The bootloader is read the same way.
Problems=''

for pair in $Trees; do
    if [ ! -d "$Dir/${pair##*:}" ]; then
        Problems="$Problems
the tree ${pair##*:} is not there"
    fi
done

if [ ! -f "$Dir/vite/manifest.json" ]; then
    Problems="$Problems
the manifest of the build of the frontend is not there"
fi

if [ ! -f "$Dir/vite/loader/boot.js" ]; then
    Problems="$Problems
the bootloader of the frontend is not there"
fi

if [ ! -d "$Dir/client" ]; then
    Problems="$Problems
the files that the frontend carries with it are not there"
fi

if [ -n "$Emoji" ]; then
    for tree in fluent-emoji twemoji; do
        if [ ! -d "$Emoji/$tree" ]; then
            Problems="$Problems
the pictures of the emoji $tree are not there"
        fi
    done
fi

if [ -n "$Problems" ]; then
    printf 'warning: %s\n' "$Problems" >&2
    printf '%s\n' 'the build of the frontend is not complete' >&2
    exit 1
fi

printf '%s\n' 'the build of the frontend is complete'

# The paths of the frontend are written into the configuration file of the
# instance, because the operator has to name them there.
#
# The section is cut out of the text of the file rather than out of its lines,
# and written back whole, so that a file whose last line names no newline of
# its own stays a file that parses.
print_paths() {
    printf 'the setting frontend.dir of the configuration file is %s\n' "$Dir"
    if [ -n "$Emoji" ]; then
        printf 'the setting frontend.emojiDir of the configuration file is %s\n' "$Emoji"
    fi
    printf 'the build of the frontend is in %s\n' "$Dir"
}

if [ "$WriteConfig" -eq 0 ]; then
    print_paths
    exit 0
fi

if [ ! -f "$ConfigPath" ]; then
    printf 'warning: the configuration file of the instance is not there: %s\n' "$ConfigPath" >&2
    print_paths
    exit 0
fi

Rest=$(awk '
    /^frontend:[ \t]*$/ { inblock = 1; next }
    inblock && /^[ \t]/ { next }
    { inblock = 0; print }
' "$ConfigPath")

Section="frontend:
  dir: $Dir"

if [ -n "$Emoji" ]; then
    Section="$Section
  emojiDir: $Emoji"
fi

printf '%s\n\n%s\n' "$Rest" "$Section" > "$ConfigPath"

printf 'the paths of the frontend are written into %s\n' "$ConfigPath"
print_paths
