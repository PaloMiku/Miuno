#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Builds the one release package that the automatic deployment reads.
#
# .DESCRIPTION
# The contract of the release is a single archive, miuno-release.tar.gz, that
# unpacks into
#
#     bin/miuno
#     frontend/vite/
#     frontend/embed_vite/
#     frontend/dist/
#     frontend/sw/
#     frontend/client/
#
# with manifest.txt and SHA256SUMS written next to it. The two archives of the
# releases before v0.6.3 (miuno-artifact.tar.gz and frontend-dist.tar.gz) are
# no output of this script, and the deployment of the server reads them no
# longer.
#
# The script does the whole production of the release: it cross-compiles the
# binary for Linux, assembles the trees of the frontend, checks the layout,
# writes the archive, unpacks it again into a temporary directory as a dry
# run, and writes the manifest and the sums. A release that fails any of the
# checks leaves no archive behind.
#
# The one tree has to be clean, because the manifest names the commit,
# and an artifact that names a commit
# that does not hold its own files is a lie. --allow-dirty lifts the check for
# a rehearsal, and the manifest then records dirty: yes, so that no rehearsal
# can pass for a release later.
#
# The emoji stay outside of the archive. The instance reads them out of the
# directory that frontend.emojiDir names, and the manifest records that, so
# the contract of the emoji is written down and no longer a guess.
#
# The release is produced on a Linux machine: the binary is built for the
# requested official target and the tar carries root as the owner of
# every file, so the archive unpacks on the server with the identity the
# service runs as, whatever identity built it.
#
# .EXAMPLE
#   bash scripts/release.sh
#   bash scripts/release.sh --allow-dirty --out ../deploy-artifacts
#   FRONTEND=/path/to/frontend bash scripts/release.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"
RepoRoot=$MIUNO_BACKEND_DIR
Frontend=${FRONTEND:-$MIUNO_FRONTEND_DIR}
FrontendAssetsDir=''
OutDir=''
TargetArch=amd64
AllowDirty=0
CleanOld=0

usage() {
    sed -n '4,44p' "$0" | sed 's/^# \{0,1\}//'
}

while [ $# -gt 0 ]; do
    case $1 in
        --out)
            [ $# -ge 2 ] || { printf '%s\n' '--out needs a directory' >&2; exit 2; }
            OutDir=$2
            shift 2
            ;;
        --out=*)
            OutDir=${1#*=}
            shift
            ;;
        --arch)
            [ $# -ge 2 ] || { printf '%s\n' '--arch needs amd64 or arm64' >&2; exit 2; }
            TargetArch=$2
            shift 2
            ;;
        --frontend-assets-dir)
            [ $# -ge 2 ] || { printf '%s\n' '--frontend-assets-dir needs a directory' >&2; exit 2; }
            FrontendAssetsDir=$2
            shift 2
            ;;
        --allow-dirty)
            AllowDirty=1
            shift
            ;;
        --clean-old)
            CleanOld=1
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

case $TargetArch in
    amd64|arm64) ;;
    *) printf 'unsupported distribution architecture: %s\n' "$TargetArch" >&2; exit 2 ;;
esac

# The version comes from the tags through the same script the build uses, so
# that a binary and its manifest can never disagree about the version.
Version=$(bash "$MIUNO_SCRIPTS_DIR/version.sh")
Commit=${MIUNO_COMMIT:-${GITHUB_SHA:-}}
if [ -z "$Commit" ]; then
    Commit=$(git -C "$MIUNO_ROOT" rev-parse --verify HEAD)
fi
Commit=${Commit,,}
if [[ ! "$Commit" =~ ^[[:xdigit:]]{40}$ ]]; then
    printf 'the distribution build needs a full 40-character commit SHA\n' >&2
    exit 2
fi
HeadCommit=$(git -C "$MIUNO_ROOT" rev-parse --verify HEAD)
if [ "$Commit" != "$HeadCommit" ]; then
    printf 'the injected commit %s does not match HEAD %s\n' "$Commit" "$HeadCommit" >&2
    exit 1
fi

# One repository holds both trees, so cleanliness is asked once, at the root.
# check_clean answers 1 when the tree is dirty and the rehearsal flag is what
# let it through, so that the manifest can say so.
check_clean() {
    if [ -n "$(git -C "$MIUNO_ROOT" status --porcelain)" ]; then
        if [ "$AllowDirty" -eq 1 ]; then
            printf 'warning: the tree is dirty; the manifest will record dirty: yes\n' >&2
            return 1
        fi
        printf 'the tree has uncommitted changes; commit or stash them, or pass --allow-dirty for a rehearsal\n' >&2
        exit 1
    fi

    return 0
}

RepoDirty=0
check_clean || RepoDirty=1

# check_tagged answers the tag that points at the head of a repository, and
# fails the release when the head carries none.
#
# The manifest records the commit and the tag together, and a tag is what a
# reader uses to find the source of a released artifact: a commit alone is not
# findable a year later, and a tag that points somewhere else is worse than no
# tag at all. The describe asks for an exact match, so a head that is merely
# ahead of a tag is not a release.
#
# A rehearsal may go without a tag, because the point of a rehearsal is to
# build what is not released yet, and the manifest then says so.
check_tagged() {
    path=$1
    name=$2

    tag=$(git -C "$path" describe --tags --exact-match 2>/dev/null || true)
    if [ -n "$tag" ]; then
        # The tag has to name a version, so that the tag of the repository
        # and the version of the manifest are one string. A tag
        # of any other shape would be recorded and then not be found by the
        # reader that looks for v<version>.
        if [ "$tag" != "v$Version" ]; then
            printf '%s is tagged %s and the version of the release is %s; ' "$name" "$tag" "$Version" >&2
            printf 'tag the head of %s v%s\n' "$name" "$Version" >&2
            exit 1
        fi
        return 0
    fi

    if [ "$AllowDirty" -eq 1 ]; then
        printf 'warning: %s is not tagged; the manifest will record no tag\n' "$name" >&2
        return 0
    fi

    printf '%s is not tagged: tag the head v%s, or pass --allow-dirty for a rehearsal\n' "$name" "$Version" >&2
    exit 1
}

check_tagged "$MIUNO_ROOT" workspace

if [ -n "$FrontendAssetsDir" ]; then
    if [ ! -d "$FrontendAssetsDir/vite" ]; then
        printf 'the staged frontend assets are not there: %s/vite\n' "$FrontendAssetsDir" >&2
        exit 1
    fi
elif [ ! -d "$Frontend/built/_frontend_vite_" ]; then
    printf 'the build of the frontend is not there: %s; run the build of the frontend first\n' \
        "$Frontend/built/_frontend_vite_" >&2
    exit 1
fi

if [ -z "$OutDir" ]; then
    candidate=$MIUNO_ARTIFACTS_DIR
    if [ -d "$candidate" ]; then
        OutDir=$candidate
    else
        OutDir=$RepoRoot/release
    fi
fi
mkdir -p "$OutDir"

# The staging directory holds the tree of the archive exactly as the archive
# holds it, so the layout check below reads the same paths the server reads.
Staging=$(mktemp -d "${TMPDIR:-/tmp}/miuno-release-XXXXXXXX")
Check=''
cleanup() {
    rm -rf -- "$Staging"
    if [ -n "$Check" ]; then
        rm -rf -- "$Check"
    fi
}
trap cleanup EXIT INT TERM

mkdir -p "$Staging/bin"

printf '== cross-compiling the Linux binary %s ==\n' "$Version"
(
    cd "$RepoRoot"
    GOOS=linux GOARCH=$TargetArch CGO_ENABLED=0 MIUNO_VERSION="$Version" \
        MIUNO_COMMIT="$Commit" OUT="$Staging/bin/miuno" bash "$MIUNO_SCRIPTS_DIR/build.sh"
) || { printf '%s\n' 'the build of the binary failed' >&2; exit 1; }

printf '%s\n' '== assembling the trees of the frontend =='
Trees='_frontend_vite_:vite _frontend_embed_vite_:embed_vite _frontend_dist_:dist _sw_dist_:sw'
for pair in $Trees; do
    if [ -n "$FrontendAssetsDir" ]; then
        from=$FrontendAssetsDir/${pair##*:}
    else
        from=$Frontend/built/${pair%%:*}
    fi
    to=$Staging/frontend/${pair##*:}
    if [ ! -d "$from" ]; then
        printf 'the build of the frontend is not there: %s\n' "$from" >&2
        exit 1
    fi
    mkdir -p "$(dirname -- "$to")"
    cp -a -- "$from" "$to"
    printf 'copied %s\n' "$from"
done

if [ -n "$FrontendAssetsDir" ]; then
    Client=$FrontendAssetsDir/client
else
    Client=$Frontend/packages/frontend/assets
fi
if [ ! -d "$Client" ]; then
    printf 'the files that the frontend carries with it are not there: %s\n' "$Client" >&2
    exit 1
fi
cp -a -- "$Client" "$Staging/frontend/client"
printf 'copied %s\n' "$Client"

cp -- "$MIUNO_ROOT/distribution/config.example.yaml" "$Staging/config.example.yaml"
cp -- "$MIUNO_ROOT/distribution/compose.example.yaml" "$Staging/compose.example.yaml"

# The layout check reads the paths the deployment of the server reads before
# one byte of the archive is written, because a package that unpacks wrong has
# to fail here and never on the server.
printf '%s\n' '== checking the layout =='
Required='bin/miuno frontend/vite/manifest.json frontend/vite/loader/boot.js frontend/embed_vite frontend/dist frontend/sw frontend/client config.example.yaml compose.example.yaml'
for path in $Required; do
    if [ ! -e "$Staging/$path" ]; then
        printf 'the layout of the release is broken: %s is missing\n' "$path" >&2
        exit 1
    fi
done

count_files() {
    find "$1" -type f | wc -l | tr -d ' '
}

printf '%s\n' '== writing the archive =='
Package=$OutDir/miuno-release.tar.gz
rm -f -- "$Package"
# The files are written with root as their owner, because the server runs the
# instance as its own user and a package that carries the identity of the
# building machine unpacks with an owner that the service is not. GNU tar, the
# tar of the machine that builds the release, names the owner with --owner;
# the bsdtar of BSD and of Windows names it with --uname and --uid instead.
OwnerArgs='--owner=root:0 --group=root:0'
if ! tar --owner=0 -cf /dev/null --files-from=/dev/null 2>/dev/null; then
    OwnerArgs='--uname=0 --gname=0 --uid=0 --gid=0'
fi
tar $OwnerArgs -czf "$Package" -C "$Staging" bin frontend config.example.yaml compose.example.yaml

# The dry run unpacks the archive and reads it back, so the check covers the
# archive and its layout, and the paths of it, exactly as the server receives
# them.
printf '%s\n' '== dry run: unpacking and reading the archive back =='
Check=$(mktemp -d "${TMPDIR:-/tmp}/miuno-release-check-XXXXXXXX")
tar -xzf "$Package" -C "$Check" || { printf '%s\n' 'the dry run could not unpack the archive' >&2; exit 1; }
for path in $Required; do
    if [ ! -e "$Check/$path" ]; then
        printf 'the archive is broken: %s is missing after the unpack\n' "$path" >&2
        exit 1
    fi
done
StagedBin=$(sha256sum "$Staging/bin/miuno" | cut -d' ' -f1)
UnpackedBin=$(sha256sum "$Check/bin/miuno" | cut -d' ' -f1)
if [ "$StagedBin" != "$UnpackedBin" ]; then
    printf '%s\n' 'the binary changed across the archive' >&2
    exit 1
fi
Entries=$(tar -tzf "$Package" | wc -l | tr -d ' ')
printf 'the archive holds %s entries and unpacks whole\n' "$Entries"

printf '%s\n' '== writing the manifest and the sums =='
BinHash=$StagedBin
# One repository, one commit. The two legacy fields are kept so that the
# deployment on the server keeps reading a manifest of the shape it knows;
# both name this same commit and tag.
#
# The commit is the one the tag points at, read as a commit rather than as
# the object the tag is. A tag of this repository is an annotated tag, and
# `rev-parse v1.2.3` answers the hash of the tag object and not the hash of the
# commit; `^{commit}` is what unwraps it.
RepoTag=$(git -C "$MIUNO_ROOT" describe --tags --exact-match 2>/dev/null || true)
if [ -n "$RepoTag" ]; then
    RepoCommit=$(git -C "$MIUNO_ROOT" rev-parse "$RepoTag^{commit}")
else
    RepoCommit=$(git -C "$MIUNO_ROOT" rev-parse HEAD)
fi
if [ "$RepoCommit" != "$Commit" ]; then
    printf 'the source commit %s does not match the injected commit %s\n' "$RepoCommit" "$Commit" >&2
    exit 1
fi
BackendTag=$RepoTag
FrontendTag=$RepoTag
BackendCommit=$RepoCommit
FrontendCommit=$RepoCommit
BuiltAt=$(date -u '+%Y-%m-%dT%H:%M:%SZ')

Files="  bin: 1
  config.example.yaml: 1
  compose.example.yaml: 1
  frontend/vite: $(count_files "$Staging/frontend/vite")
  frontend/embed_vite: $(count_files "$Staging/frontend/embed_vite")
  frontend/dist: $(count_files "$Staging/frontend/dist")
  frontend/sw: $(count_files "$Staging/frontend/sw")
  frontend/client: $(count_files "$Staging/frontend/client")"

DirtyLine=''
if [ "$RepoDirty" -eq 1 ]; then
    DirtyLine='dirty: yes'
fi

ManifestPath=$OutDir/manifest.txt
{
    printf 'version: %s\n' "$Version"
    printf 'package: miuno-release.tar.gz\n'
    printf 'layout: 1\n'
    printf 'backend_commit: %s\n' "$BackendCommit"
    printf 'backend_tag: %s\n' "$BackendTag"
    printf 'frontend_commit: %s\n' "$FrontendCommit"
    printf 'frontend_tag: %s\n' "$FrontendTag"
    printf 'built_at_utc: %s\n' "$BuiltAt"
    if [ -n "$DirtyLine" ]; then
        printf '%s\n' "$DirtyLine"
    fi
    printf 'bin_sha256: %s\n' "$BinHash"
    printf 'emoji: not in the package; the instance reads them out of frontend.emojiDir\n'
    printf 'files:\n'
    printf '%s\n' "$Files"
} > "$ManifestPath"

# The sums cover every file of the release, so a transfer that cut a file
# short is found by one command on the server.
(
    cd "$OutDir"
    sha256sum miuno-release.tar.gz manifest.txt > SHA256SUMS
)

if [ "$CleanOld" -eq 1 ]; then
    for old in miuno-artifact.tar.gz frontend-dist.tar.gz; do
        if [ -e "$OutDir/$old" ]; then
            rm -f -- "$OutDir/$old"
            printf 'removed the archive of the old layout: %s\n' "$old"
        fi
    done
fi

printf '\nrelease %s is in %s\n' "$Version" "$OutDir"
cat "$ManifestPath"
if [ "$RepoDirty" -eq 1 ]; then
    printf '%s\n' 'warning: this is a rehearsal: the trees were dirty, and the archive must never ship in this state' >&2
fi
