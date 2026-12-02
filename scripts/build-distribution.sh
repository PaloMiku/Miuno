#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# Build official Linux distributions from one Web build and native target builds.
set -euo pipefail

# shellcheck source=_layout.sh
. "$(dirname -- "$0")/_layout.sh"

Root=$MIUNO_ROOT
Scripts=$MIUNO_SCRIPTS_DIR
Web=$MIUNO_FRONTEND_DIR
Mode=all
if [ $# -gt 0 ]; then
	case $1 in
		all|web|target|assemble|finalize) Mode=$1; shift ;;
	esac
fi

Version=${MIUNO_VERSION:-}
Commit=${MIUNO_COMMIT:-${GITHUB_SHA:-}}
if [ -z "$Version" ]; then
	Version=$(bash "$Scripts/version.sh")
fi
if [ -z "$Commit" ]; then
	Commit=$(git -C "$Root" rev-parse --verify HEAD)
fi
Commit=$(printf '%s' "$Commit" | tr '[:upper:]' '[:lower:]')

OutDir=''
WebDir=''
Amd64Dir=''
Arm64Dir=''
TargetArch=all
StrictTag=0
while [ $# -gt 0 ]; do
	case $1 in
		--out|--output)
			[ $# -ge 2 ] || { printf '%s needs a directory\n' "$1" >&2; exit 2; }
			OutDir=$2
			shift 2
			;;
		--web-dir)
			[ $# -ge 2 ] || { printf '%s\n' '--web-dir needs a directory' >&2; exit 2; }
			WebDir=$2
			shift 2
			;;
		--amd64-dir)
			[ $# -ge 2 ] || { printf '%s\n' '--amd64-dir needs a directory' >&2; exit 2; }
			Amd64Dir=$2
			shift 2
			;;
		--arm64-dir)
			[ $# -ge 2 ] || { printf '%s\n' '--arm64-dir needs a directory' >&2; exit 2; }
			Arm64Dir=$2
			shift 2
			;;
		--arch)
			[ $# -ge 2 ] || { printf '%s\n' '--arch needs amd64, arm64, or all' >&2; exit 2; }
			TargetArch=$2
			shift 2
			;;
		--version)
			[ $# -ge 2 ] || { printf '%s\n' '--version needs a value' >&2; exit 2; }
			Version=$2
			shift 2
			;;
		--commit)
			[ $# -ge 2 ] || { printf '%s\n' '--commit needs a full SHA' >&2; exit 2; }
			Commit=$(printf '%s' "$2" | tr '[:upper:]' '[:lower:]')
			shift 2
			;;
		--strict-tag)
			StrictTag=1
			shift
			;;
		-h|--help)
			cat <<'USAGE'
Usage:
  bash scripts/build-distribution.sh [all] --out DIR [--arch all|amd64|arm64]
  bash scripts/build-distribution.sh web --out DIR
  bash scripts/build-distribution.sh target --arch amd64|arm64 --web-dir DIR --out DIR [--strict-tag]
  bash scripts/build-distribution.sh assemble --web-dir DIR [--amd64-dir DIR] [--arm64-dir DIR] --out DIR
  bash scripts/build-distribution.sh finalize --out DIR

The default all mode builds Web once, builds the requested official targets,
assembles Core Binary and Full Bundle artifacts, then writes manifest.json
and SHA256SUMS. Output directories must not already exist, except for finalize.
USAGE
			exit 0
			;;
		*)
			printf 'unknown argument: %s\n' "$1" >&2
			exit 2
			;;
	esac
done

case $TargetArch in
	all|amd64|arm64) ;;
	*) printf 'unsupported distribution architecture: %s\n' "$TargetArch" >&2; exit 2 ;;
esac

if [[ ! "$Commit" =~ ^[[:xdigit:]]{40}$ ]]; then
	printf 'distribution: a full 40-character source commit SHA is required\n' >&2
	exit 2
fi
if [[ ! "$Version" =~ ^[0-9A-Za-z.+-]+$ ]]; then
	printf 'distribution: invalid version for an artifact filename: %s\n' "$Version" >&2
	exit 2
fi
ResolvedVersion=$(MIUNO_VERSION="$Version" bash "$Scripts/version.sh")
if [ "$ResolvedVersion" != "$Version" ]; then
	printf 'distribution: version is not valid SemVer: %s\n' "$Version" >&2
	exit 2
fi

SourceDirty=false
if [ -n "$(git -C "$Root" status --porcelain)" ]; then
	SourceDirty=true
fi

Working=''
cleanup() {
	if [ -n "$Working" ] && [ -d "$Working" ]; then
		rm -rf -- "$Working"
	fi
}
trap cleanup EXIT INT TERM

begin_output() {
	if [ -z "$OutDir" ]; then
		printf 'distribution: --out is required\n' >&2
		exit 2
	fi
	if [ -e "$OutDir" ] || [ -L "$OutDir" ]; then
		printf 'distribution: output path already exists: %s\n' "$OutDir" >&2
		exit 1
	fi
	parent=$(dirname -- "$OutDir")
	mkdir -p -- "$parent"
	Working=$(mktemp -d "$parent/.miuno-distribution-XXXXXXXX")
}

build_web_stage() {
	local output=$1
	mkdir -p -- "$output"
	printf '== production Web build: %s ==\n' "$Version"
	(
		cd "$Web"
		pnpm build
	)
	bash "$Scripts/frontend-assets.sh" --frontend "$Web" --dir "$output/frontend" --no-config
	tar -czf "$output/miuno-v$Version-web-assets.tar.gz" -C "$output" frontend
}

build_target_stage() {
	local arch=$1 web_dir=$2 output=$3
	local release_dir="$output/.release"
	local unpack_dir="$output/.unpacked"
	local full_name="miuno-v$Version-linux-$arch-full.tar.gz"
	local core_name="miuno-v$Version-linux-$arch"
	local binary info expected host_arch file_info

	if [ ! -d "$web_dir/frontend" ]; then
		printf 'distribution: staged Web assets are missing: %s/frontend\n' "$web_dir" >&2
		exit 1
	fi
	mkdir -p -- "$output" "$release_dir" "$unpack_dir"
	printf '== Core and Full Bundle: linux/%s ==\n' "$arch"
	if [ "$StrictTag" -eq 1 ]; then
		MIUNO_VERSION="$Version" MIUNO_COMMIT="$Commit" \
			bash "$Scripts/release.sh" --arch "$arch" \
			--frontend-assets-dir "$web_dir/frontend" --out "$release_dir"
	else
		MIUNO_VERSION="$Version" MIUNO_COMMIT="$Commit" \
			bash "$Scripts/release.sh" --arch "$arch" \
			--frontend-assets-dir "$web_dir/frontend" --allow-dirty --out "$release_dir"
	fi

	tar -xzf "$release_dir/miuno-release.tar.gz" -C "$unpack_dir"
	binary="$unpack_dir/bin/miuno"
	file_info=$(file "$binary")
	case $arch in
		amd64)
			if [[ ! "$file_info" =~ x86-64 ]]; then
				printf 'distribution: expected an amd64 ELF, got: %s\n' "$file_info" >&2
				exit 1
			fi
			;;
		arm64)
			if [[ ! "$file_info" =~ (aarch64|ARM64) ]]; then
				printf 'distribution: expected an arm64 ELF, got: %s\n' "$file_info" >&2
				exit 1
			fi
			;;
	esac

	host_arch=$(uname -m)
	case $host_arch in
		x86_64) host_arch=amd64 ;;
		aarch64|arm64) host_arch=arm64 ;;
		*) host_arch=unknown ;;
	esac
	if [ "$host_arch" = "$arch" ]; then
		info=$("$binary" --build-info)
		expected="{\"name\":\"Miuno\",\"version\":\"$Version\",\"commit\":\"$Commit\"}"
		if [ "$info" != "$expected" ] || [ "$("$binary" --version)" != "$Version" ]; then
			printf 'distribution: native binary identity check failed for linux/%s\n' "$arch" >&2
			exit 1
		fi
		printf 'PASS native binary identity: linux/%s commit=%s\n' "$arch" "$Commit"
	else
		strings "$binary" | grep -F -- "$Commit" >/dev/null || {
			printf 'distribution: the binary does not contain commit %s\n' "$Commit" >&2
			exit 1
		}
		printf 'PARTIAL cross-build only: linux/%s must run on a native runner\n' "$arch"
	fi

	cp -- "$binary" "$output/$core_name"
	cp -- "$release_dir/miuno-release.tar.gz" "$output/$full_name"
	rm -rf -- "$release_dir" "$unpack_dir"
}

copy_target_assets() {
	local arch=$1 source_dir=$2 output=$3
	local core_name="miuno-v$Version-linux-$arch"
	local full_name="miuno-v$Version-linux-$arch-full.tar.gz"
	local name
	if [ ! -d "$source_dir" ]; then
		printf 'distribution: linux/%s target directory is missing: %s\n' "$arch" "$source_dir" >&2
		return 1
	fi
	for name in "$core_name" "$full_name"; do
		if [ ! -f "$source_dir/$name" ]; then
			printf 'distribution: required target artifact is missing: %s/%s\n' "$source_dir" "$name" >&2
			return 1
		fi
		cp -- "$source_dir/$name" "$output/$name"
	done
}

assemble_stage() {
	local output=$1
	local asset size
	if [ -z "$WebDir" ] || [ ! -f "$WebDir/miuno-v$Version-web-assets.tar.gz" ]; then
		printf 'distribution: staged Web archive is missing for %s\n' "$Version" >&2
		exit 1
	fi
	mkdir -p -- "$output"
	cp -- "$WebDir/miuno-v$Version-web-assets.tar.gz" "$output/miuno-v$Version-web-assets.tar.gz"
	cp -- "$Root/distribution/config.example.yaml" "$output/config.example.yaml"
	cp -- "$Root/distribution/compose.example.yaml" "$output/compose.example.yaml"
	if [ -n "$Amd64Dir" ]; then copy_target_assets amd64 "$Amd64Dir" "$output"; fi
	if [ -n "$Arm64Dir" ]; then copy_target_assets arm64 "$Arm64Dir" "$output"; fi
	if [ -z "$Amd64Dir" ] && [ -z "$Arm64Dir" ]; then
		printf 'distribution: provide at least one target directory\n' >&2
		exit 2
	fi
	for asset in "$output"/*; do
		[ -f "$asset" ] || continue
		size=$(wc -c < "$asset")
		size=$(printf '%s' "$size" | tr -d ' ')
		printf 'assembled %s (%s bytes)\n' "$(basename -- "$asset")" "$size"
	done
}

finalize_directory() {
	if [ ! -d "$1" ]; then
		printf 'distribution: metadata target does not exist: %s\n' "$1" >&2
		exit 1
	fi
	node "$Scripts/distribution-manifest.mjs" \
		--directory "$1" --version "$Version" --commit "$Commit" --source-dirty "$SourceDirty"
}

case $Mode in
	web)
		begin_output
		build_web_stage "$Working"
		mv -- "$Working" "$OutDir"
		Working=''
		;;
	target)
		if [ "$TargetArch" = all ] || [ -z "$WebDir" ]; then
			printf 'distribution: target needs --arch amd64|arm64 and --web-dir\n' >&2
			exit 2
		fi
		begin_output
		build_target_stage "$TargetArch" "$WebDir" "$Working"
		mv -- "$Working" "$OutDir"
		Working=''
		;;
	assemble)
		begin_output
		assemble_stage "$Working/final"
		mv -- "$Working/final" "$OutDir"
		;;
	finalize)
		if [ -z "$OutDir" ]; then
			printf 'distribution: finalize needs --out DIR\n' >&2
			exit 2
		fi
		finalize_directory "$OutDir"
		;;
	all)
		if [ "$TargetArch" = all ]; then
			arches=(amd64 arm64)
		else
			arches=("$TargetArch")
		fi
		begin_output
		build_web_stage "$Working/web"
		for arch in "${arches[@]}"; do
			build_target_stage "$arch" "$Working/web" "$Working/$arch"
		done
		WebDir="$Working/web"
		Amd64Dir=''
		Arm64Dir=''
		for arch in "${arches[@]}"; do
			if [ "$arch" = amd64 ]; then Amd64Dir="$Working/amd64"; fi
			if [ "$arch" = arm64 ]; then Arm64Dir="$Working/arm64"; fi
		done
		assemble_stage "$Working/final"
		finalize_directory "$Working/final"
		mv -- "$Working/final" "$OutDir"
		;;
esac

