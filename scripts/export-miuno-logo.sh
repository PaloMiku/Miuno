#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only
# Export the editable star-orbit symbol to the client and embedded server assets.
set -eu
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"
assets=$MIUNO_FRONTEND_DIR/packages/frontend/assets
backend=$MIUNO_BACKEND_DIR/internal/assets/backend
symbol=$assets/miuno/brand/symbol.svg
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
rsvg-convert -w 1024 -h 1024 "$symbol" -o "$work/symbol.png"
magick "$work/symbol.png" -resize 256x256 -strip "$assets/about-icon.png"
for variant in dark white; do
    color='#392b80'
    out=$assets/miuno-wordmark.png
    if [ "$variant" = white ]; then color='#ffffff'; out=$assets/miuno-wordmark-white.png; fi
    magick -size 640x177 xc:none \( "$work/symbol.png" -resize 175x175 \) -gravity west -composite \
        -font DejaVu-Sans-Bold-Oblique -fill "$color" -pointsize 92 -gravity west -annotate +178+0 'Miuno' -strip "$out"
done
magick "$assets/about-icon.png" -define icon:auto-resize=48,32,16 "$backend/favicon.ico"
magick "$assets/about-icon.png" -resize 128x128 -strip "$backend/favicon.png"
for spec in '180 156 apple-touch-icon.png' '192 150 icons/192.png' '512 399 icons/512.png' '300 248 splash.png' '256 216 avatar.png'; do
    read -r size inset name <<< "$spec"
    magick -size "${size}x${size}" 'xc:#F3EFFF' \( "$work/symbol.png" -resize "${inset}x${inset}" \) -gravity center -composite -strip "$backend/$name"
done
magick -size 288x288 xc:white \( "$work/symbol.png" -resize 288x288 -alpha extract \) -alpha off -compose CopyOpacity -composite -strip "$backend/mi-white.png"
printf 'miuno-logo: exported star-orbit symbol and wordmarks\n'
