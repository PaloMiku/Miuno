#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Prints the version of the checkout.
#
# .DESCRIPTION
# The version follows Semantic Versioning 2.0.0, and the release tag of the
# repository is the only place that names a release. Nothing in the tree names
# a version by hand, so a release is a tag and only a tag.
#
#     clean at v0.2.0                   0.2.0
#     one fix after v0.1.0              0.1.1-dev.1.g1350e78
#     one feat after v0.1.0             0.1.1-dev.1.g1350e78
#     working tree changes              ...dev.1.g1350e78.dirty
#
# The version of a build that is not the release itself names the version the
# release will carry, how many commits the checkout is past the last tag, and
# the commit:
#
#     X.Y.Z-dev.N.gSHA[.dirty]
#
# N is the number of commits since the tag and rises by one with every commit,
# so two builds of one commit answer the same string and a later build of the
# same line sorts above an earlier one. A release tag sorts above every build
# that follows it. The build metadata of SemVer is not used, because the
# version becomes the name of a locale file and a cache key.
#
# The version after a tag is computed from the commits since it:
#
#     a breaking change (! or BREAKING CHANGE)   1.x: MAJOR, 0.x: MINOR
#     anything else                              PATCH
#
# A feat raises nothing on its own: a MINOR bump names a release the
# maintainer decided on, and only the tag of that release carries it. The
# development builds stay on the patch line of the last release, so the
# version of a build never jumps a level that no one asked for.
#
# A tag that carries a pre-release (v0.2.0-rc.1) names the pre-release itself
# when the build is clean and on the tag, and a build after it appends the
# commits and the commit:
#
#     v0.2.0-rc.1, clean                      0.2.0-rc.1
#     one commit after v0.2.0-rc.1            0.2.0-rc.1.1.g1350e78
#
# The pre-release identifiers order the builds between the candidate and the
# next candidate or the release: rc.1 < rc.1.1 < rc.2 < 0.2.0.
#
# A checkout with no release tag is named 0.0.1-dev.<count>.g<sha>, and a
# checkout that is not in a git repository at all is named
# 0.0.1-dev.0.gunknown, so that a tarball build still names something.
#
# MIUNO_VERSION names the version of a build that has no git history of its
# own, which is a build in a container: the build context of the image holds no
# .git, so the tag is passed to it. The value must be a SemVer 2.0.0 version;
# a value that is not one is reported and the version of the checkout is used
# instead.
#
# scripts/version.mjs of the client follows the same rules, and it must
# answer the same string: a release names one version in this one repository.
#
# .EXAMPLE
#   bash scripts/version.sh
#   MIUNO_VERSION=0.2.0 bash scripts/version.sh
set -u

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"
# The one repository is the checkout whose tag names the release.
RepoRoot=$MIUNO_ROOT
cd "$RepoRoot" || exit 1

# The grammar of a SemVer 2.0.0 version, from https://semver.org/#is-there-a-suggested-regular-expression-regex-to-check-a-semver-string.
SemVerRegex='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-((0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)(\.(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*))?(\+([0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*))?$'

# next_version raises the version of the last release by the kind of the commits
# since it, and answers a version that sorts above that release.
#
# A feat raises nothing: a MINOR bump names a release the maintainer decided
# on, and only the tag of that release carries it. A major version of zero is
# the version whose API is not stable, so a breaking change still raises the
# minor version there. From 1.0 a breaking change raises the major version.
next_version() {
    local base=$1 breaking=$2 major minor patch
    IFS=. read -r major minor patch <<< "$base"

    if [ "$breaking" -eq 1 ]; then
        if [ "$major" -eq 0 ]; then
            minor=$((minor + 1))
            patch=0
        else
            major=$((major + 1))
            minor=0
            patch=0
        fi
    else
        patch=$((patch + 1))
    fi

    printf '%s.%s.%s' "$major" "$minor" "$patch"
}

if [ -n "${MIUNO_VERSION:-}" ]; then
    if [[ "$MIUNO_VERSION" =~ $SemVerRegex ]]; then
        printf '%s\n' "$MIUNO_VERSION"
        exit 0
    fi
    printf 'version: MIUNO_VERSION=%s is not a SemVer 2.0.0 version; the version of the checkout is used\n' "$MIUNO_VERSION" >&2
fi

# The version of a repository with no commit at all. There is no commit to
# count and none to name, and a build that is not the release is a development
# build of the first version.
Head=$(git rev-parse --verify HEAD 2>/dev/null)
if [ -z "$Head" ]; then
    printf '0.0.1-dev.0.gunknown\n'
    exit 0
fi

CommitHash=$(git rev-parse --short HEAD 2>/dev/null)
if [ -z "$CommitHash" ]; then
    CommitHash='unknown'
fi

Dirty=''
if ! git diff --quiet 2>/dev/null || ! git diff --cached --quiet 2>/dev/null; then
    Dirty='.dirty'
fi

Describe=$(git describe --tags --match 'v[0-9]*' --long --dirty 2>/dev/null)
Status=$?

# A repository without a release tag names the first development version and
# the number of commits it holds, so that the name still tracks the checkout.
if [ "$Status" -ne 0 ] || [ -z "$Describe" ]; then
    Count=$(git rev-list --count HEAD 2>/dev/null)
    if [ -z "$Count" ]; then
        Count=0
    fi
    printf '0.0.1-dev.%s.g%s%s\n' "$Count" "$CommitHash" "$Dirty"
    exit 0
fi

# `git describe --long` writes `<tag>-<count>-g<sha>`, and adds `-dirty` after
# it when the tree is dirty. The tag may carry a pre-release of its own, and
# the hyphens of it are why the fields are read from the right rather than
# split from the left.
if [[ "$Describe" =~ ^v([0-9]+\.[0-9]+\.[0-9]+)(-[0-9A-Za-z.-]+)?-([0-9]+)-g([0-9a-f]+)(-dirty)?$ ]]; then
    Base=${BASH_REMATCH[1]}
    Pre=${BASH_REMATCH[2]}
    Count=${BASH_REMATCH[3]}
    Hash=${BASH_REMATCH[4]}
else
    # A tag that is not a SemVer release is not a release, so the checkout is
    # named the way a checkout without a tag is.
    Count=$(git rev-list --count HEAD 2>/dev/null)
    if [ -z "$Count" ]; then
        Count=0
    fi
    printf '0.0.1-dev.%s.g%s%s\n' "$Count" "$CommitHash" "$Dirty"
    exit 0
fi

# A clean build of the tag is the release itself.
if [ "$Count" = "0" ] && [ -z "$Dirty" ]; then
    printf '%s%s\n' "$Base" "$Pre"
    exit 0
fi

# A build after a pre-release tag stays on the version of the candidate, and
# names how far past the candidate it is: rc.1 < rc.1.1 < rc.2 < the release.
if [ -n "$Pre" ]; then
    printf '%s%s.%s.g%s%s\n' "$Base" "$Pre" "$Count" "$Hash" "$Dirty"
    exit 0
fi

# The kind of the commits since the tag names the next release version. A feat
# is not read here on purpose: a MINOR bump names a release the maintainer
# decided on, and only the tag of that release carries it.
Breaking=0
Tag=$(git describe --tags --match 'v[0-9]*' --abbrev=0 2>/dev/null)
if [ -n "$Tag" ]; then
    while IFS= read -r Subject; do
        if [[ "$Subject" =~ ^[A-Za-z]+(\([^\)]*\))?! ]]; then
            Breaking=1
        fi
    done < <(git log --format=%s "$Tag"..HEAD 2>/dev/null)
    if git log --format=%b "$Tag"..HEAD 2>/dev/null | grep -qE 'BREAKING[ -]CHANGE'; then
        Breaking=1
    fi
fi

Next=$(next_version "$Base" "$Breaking")
printf '%s-dev.%s.g%s%s\n' "$Next" "$Count" "$Hash" "$Dirty"
