#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Exports the Miuno Visual Identity assets used by the client and the server.
#
# .DESCRIPTION
# The editable star-orbit SVG owns the Symbol geometry. Character source
# images remain under docs/design/assets/miuno/source so the frontend deploy
# step does not copy the large editable master files to every instance. This
# script exports the logo first, then derives the illustrations.
#
# .EXAMPLE
#   bash scripts/export-miuno-brand-assets.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

asset_dir=$MIUNO_FRONTEND_DIR/packages/frontend/assets/miuno
source_dir=$MIUNO_DOCS_DIR/design/assets/miuno/source
about_icon=$MIUNO_FRONTEND_DIR/packages/frontend/assets/about-icon.png
wordmark=$MIUNO_FRONTEND_DIR/packages/frontend/assets/miuno-wordmark.png
backend_assets=$MIUNO_BACKEND_DIR/internal/assets/backend
tutorial_assets=$MIUNO_FRONTEND_DIR/packages/frontend/assets/tutorial

command -v magick >/dev/null
test -f "$about_icon"
test -f "$wordmark"
test -f "$source_dir/star-orbit-welcome.png"
test -f "$source_dir/miu-fullbody.png"
test -f "$source_dir/miu-turnaround-expressions.png"

mkdir -p \
    "$asset_dir/illustrations" \
    "$backend_assets/icons" \
    "$backend_assets/miuno/illustrations" \
    "$tutorial_assets"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# The character has no mascot: the instance shows no picture of it and the
# widget that showed it is gone. The crops of the character are still needed
# here, because the portrait of the illustrations is a crop of a face, so they
# are written into the scratch directory and not into the assets of the
# client, which the deployment serves.
mkdir -p "$work/mascot/expressions"
character_dir=$work/mascot

avatar() {
    if [ "${2##*.}" = png ]; then
        magick "$1" -crop 720x720+150+20 +repage -resize 512x512 \
            -colors 256 -strip "PNG8:$2"
    else
        magick "$1" -crop 720x720+150+20 +repage -resize 512x512 -strip \
            -quality 84 -define webp:method=6 "$2"
    fi
}

# Keep all icon and wordmark derivatives in sync with the editable symbol.
bash "$MIUNO_ROOT/scripts/export-miuno-logo.sh"

magick "$source_dir/miu-fullbody.png" \
    -crop 940x1536+42+0 +repage -resize 720x1176 -strip \
    -quality 84 -define webp:method=6 "$character_dir/fullbody.webp"
magick "$source_dir/miu-fullbody.png" \
    -crop 900x880+62+10 +repage -resize 900x880 -strip \
    -quality 84 -define webp:method=6 "$character_dir/halfbody.webp"
avatar "$source_dir/miu-fullbody.png" "$character_dir/avatar.png"
avatar "$source_dir/miu-fullbody.png" "$character_dir/avatar.webp"
avatar "$source_dir/miu-fullbody.png" "$tutorial_assets/miu.webp"

magick "$source_dir/miu-chibi.png" -resize 768x768 -strip \
    -quality 84 -define webp:method=6 "$character_dir/chibi.webp"
magick "$source_dir/star-orbit-welcome.png" -resize 1600x900^ \
    -gravity center -extent 1600x900 -strip -quality 82 \
    -define webp:method=6 "$asset_dir/illustrations/welcome.webp"
magick "$asset_dir/illustrations/welcome.webp" -strip -quality 58 \
    "$asset_dir/illustrations/welcome.avif"

sheet=$source_dir/miu-turnaround-expressions.png
expressions=(cheerful sleepy surprised thoughtful determined laughing)
x=969
y=13
index=0
for row in 0 1 2; do
    for col in 0 1; do
        name=${expressions[$index]}
        width=268
        height=313
        x=969
        y=13
        if [ "$col" -eq 1 ]; then
            x=1246
            width=277
        fi
        if [ "$row" -eq 1 ]; then
            height=304
            y=341
        elif [ "$row" -eq 2 ]; then
            height=325
            y=660
        fi
        margin=8
        x=$((x + margin))
        y=$((y + margin))
        width=$((width - margin * 2))
        height=$((height - margin * 2))
        magick "$sheet" -crop "${width}x${height}+${x}+${y}" +repage \
            -resize 500x500 -background "#FFF8F2" -gravity center \
            -extent 512x512 -strip -quality 84 -define webp:method=6 \
            "$character_dir/expressions/${name}.webp"
        index=$((index + 1))
    done
done

portrait_circle() {
    local expression=$1
    local size=$2
    local output=$3
    local radius=$((size / 2))
    magick -size "${size}x${size}" xc:none -fill white \
        -draw "circle ${radius},${radius} ${radius},0" "$work/mask.png"
    magick "$expression" -resize "${size}x${size}^" -gravity center \
        -extent "${size}x${size}" "$work/mask.png" -alpha off \
        -compose CopyOpacity -composite "$output"
}

for name in not-found server-error offline; do
    source=$asset_dir/illustrations/$name.svg
    output=$asset_dir/illustrations/$name.webp
    rendered=$work/$name-rendered.png
    expression=$character_dir/expressions/sleepy.webp
    x=204
    y=79
    size=392
    case "$name" in
        not-found) expression=$character_dir/expressions/thoughtful.webp ;;
        server-error) expression=$character_dir/expressions/surprised.webp ;;
        offline)
            expression=$character_dir/expressions/determined.webp
            x=184
            y=74
            ;;
    esac
    portrait_circle "$expression" "$size" "$work/portrait.png"
    magick -background none -density 144 "$source" -strip -quality 84 \
        -resize "800x600!" "$rendered"
    magick "$rendered" "$work/portrait.png" -geometry "+${x}+${y}" \
        -compose over -composite -strip -quality 84 \
        -define webp:method=6 "$output"
    cp "$output" "$backend_assets/miuno/illustrations/$name.webp"
done

dimension() {
    magick identify -format '%wx%h' "$1"
}

test "$(dimension "$backend_assets/icons/192.png")" = 192x192
test "$(dimension "$backend_assets/icons/512.png")" = 512x512
test "$(dimension "$character_dir/avatar.png")" = 512x512
test "$(dimension "$asset_dir/illustrations/welcome.webp")" = 1600x900
test "$(dimension "$asset_dir/illustrations/not-found.webp")" = 800x600
test "$(find "$character_dir/expressions" -name '*.webp' | wc -l)" -eq 6

printf 'miuno-assets: exported Symbol, Miu and illustrations\n'
