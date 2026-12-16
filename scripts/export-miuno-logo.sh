#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
# Export raster icons from the editable vector brand assets.
set -eu
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"
assets=$MIUNO_FRONTEND_DIR/packages/frontend/assets
backend=$MIUNO_BACKEND_DIR/internal/assets/backend
symbol=$assets/miuno/brand/symbol.svg
wordmark=$assets/miuno/brand/wordmark.svg
wordmark_white=$assets/miuno/brand/wordmark-white.svg
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
test -s "$symbol"
test -s "$wordmark"
test -s "$wordmark_white"
rsvg-convert -w 1024 -h 1024 "$symbol" -o "$work/symbol.png"
magick "$work/symbol.png" -define icon:auto-resize=48,32,16 "$backend/favicon.ico"
magick "$work/symbol.png" -resize 128x128 -strip "$backend/favicon.png"
for spec in '180 156 apple-touch-icon.png' '192 150 icons/192.png' '512 399 icons/512.png' '300 248 splash.png' '256 216 avatar.png'; do
    read -r size inset name <<< "$spec"
    magick -size "${size}x${size}" 'xc:#F3EFFF' \( "$work/symbol.png" -resize "${inset}x${inset}" \) -gravity center -composite -strip "$backend/$name"
done
magick -size 288x288 xc:white \( "$work/symbol.png" -resize 288x288 -alpha extract \) -alpha off -compose CopyOpacity -composite -strip "$backend/mi-white.png"
printf 'miuno-logo: exported server icons from the vector symbol\n'
