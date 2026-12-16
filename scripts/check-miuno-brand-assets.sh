#!/usr/bin/env bash
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# .SYNOPSIS
# Checks the Miuno logo and the assets of the instance.
#
# .DESCRIPTION
# The client is the upstream Misskey client with the logo and the name of the
# instance kept as Miuno. The check covers the brand assets that the client
# serves, the icon and splash assets of the backend, and the absence of the
# client customisations that the upstream client replaced.
#
# The editable symbol is the source of the icon; the wordmarks are the same
# identity in the two colours the welcome screen uses. All client brand assets
# are vector files, and the server derivatives are rendered from the symbol.
# Misskey protocol identifiers and the AGPL notices are deliberately accepted
# for compatibility.
#
# .EXAMPLE
#   bash scripts/check-miuno-brand-assets.sh
set -eu

# shellcheck source=_layout.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/_layout.sh"

frontend_assets=$MIUNO_FRONTEND_DIR/packages/frontend/assets
backend_assets=$MIUNO_BACKEND_DIR/internal/assets/backend

command -v magick >/dev/null
command -v rg >/dev/null

fail() {
    printf 'miuno-brand: %s\n' "$*" >&2
    exit 1
}

require_file() {
    test -s "$1" || fail "missing or empty file: $1"
}

dimension() {
    magick identify -format '%wx%h' "$1"
}

assert_dimension() {
    local file=$1
    local expected=$2
    local actual
    actual=$(dimension "$file")
    test "$actual" = "$expected" ||
        fail "$file is $actual, want $expected"
}

assert_opaque() {
    local file=$1
    local opaque
    opaque=$(magick identify -format '%[opaque]' "$1")
    test "$opaque" = True ||
        fail "$file must be opaque for maskable/PWA use"
}

brand_symbol=$frontend_assets/miuno/brand/symbol.svg
brand_wordmark=$frontend_assets/miuno/brand/wordmark.svg
brand_wordmark_white=$frontend_assets/miuno/brand/wordmark-white.svg

assert_svg() {
    local file=$1
    local view_box=$2
    local size=$3
    rg -q '<svg ' "$file" || fail "$file is not an SVG"
    rg -q "<svg[^>]*viewBox=\"$view_box\"" "$file" ||
        fail "$file has the wrong viewBox"
    rg -Fq "$size" "$file" || fail "$file has the wrong intrinsic size"
    rg -q '<path ' "$file" || fail "$file has no vector paths"
    if rg -q 'data:image|<image\b' "$file"; then
        fail "$file embeds a raster image"
    fi
}

required=(
    "$brand_symbol"
    "$brand_wordmark"
    "$brand_wordmark_white"
)
for file in "${required[@]}"; do
    require_file "$file"
done

assert_svg "$brand_symbol" '0 0 256 256' 'width="256" height="256"'
assert_svg "$brand_wordmark" '0 0 640 177' 'width="640" height="177"'
assert_svg "$brand_wordmark_white" '0 0 640 177' 'width="640" height="177"'

for path in \
    "$frontend_assets/about-icon.png" \
    "$frontend_assets/miuno-wordmark.png" \
    "$frontend_assets/miuno-wordmark-white.png" \
    "$frontend_assets/misskey.svg"; do
    test ! -e "$path" || fail "the raster logo is still there: $path"
done

rg -q 'MIUNO_WORDMARK_WHITE_URL' "$MIUNO_CLIENT_SRC/pages/welcome.entrance.classic.vue" ||
    fail "the classic welcome screen does not use the vector wordmark"
rg -q 'MIUNO_WORDMARK_WHITE_URL' "$MIUNO_CLIENT_SRC/pages/welcome.entrance.simple.vue" ||
    fail "the simple welcome screen does not use the vector wordmark"
rg -q 'MIUNO_WORDMARK_WHITE_URL' "$MIUNO_CLIENT_SRC/pages/qr.show.vue" ||
    fail "the QR screen does not use the vector wordmark"

rg -q 'Welcome to Miuno!' "$MIUNO_CLIENT_SRC/pages/welcome.setup.vue" ||
    fail "the setup screen does not name Miuno"
rg -q 'Miuno Logo' "$MIUNO_CLIENT_SRC/pages/qr.show.vue" ||
    fail "the QR screen does not name the Miuno logo"
rg -q 'Miuno' "$MIUNO_FRONTEND_DIR/locales/en-US.yml" ||
    fail "the English locale does not carry the Miuno name"
rg -q 'Miuno' "$MIUNO_FRONTEND_DIR/locales/ja-JP.yml" ||
    fail "the Japanese locale does not carry the Miuno name"
rg -q 'Miuno' "$MIUNO_FRONTEND_DIR/locales/zh-CN.yml" ||
    fail "the Chinese locale does not carry the Miuno name"

# The upstream client replaced the Miuno client surface. A reference that
# comes back is caught here rather than shipped. The versioned API client of
# `utility/miuno-api.ts` is a recorded divergence of the return (B39), not the
# retired surface, so only its retired siblings are listed.
for path in \
    "$MIUNO_CLIENT_SRC/api" \
    "$MIUNO_CLIENT_SRC/blog" \
    "$MIUNO_FRONTEND_DIR/miuno-locales" \
    "$frontend_assets/miuno/illustrations" \
    "$frontend_assets/miuno/mascot"; do
    test ! -e "$path" || fail "the retired Miuno client surface is still there: $path"
done

if rg -n 'miuno-locales|miunoLocale' \
    "$MIUNO_CLIENT_SRC" \
    "$MIUNO_FRONTEND_DIR/packages/frontend-embed/src" \
    "$MIUNO_FRONTEND_DIR/packages/sw/src" \
    --glob '!**/node_modules/**' \
    --glob '!**/*.map'; then
    fail "a reference to the retired Miuno client surface is still there"
fi

assert_dimension "$backend_assets/favicon.png" 128x128
assert_dimension "$backend_assets/apple-touch-icon.png" 180x180
assert_dimension "$backend_assets/avatar.png" 256x256
assert_dimension "$backend_assets/splash.png" 300x300
assert_dimension "$backend_assets/icons/192.png" 192x192
assert_dimension "$backend_assets/icons/512.png" 512x512
assert_opaque "$backend_assets/icons/192.png"
assert_opaque "$backend_assets/icons/512.png"
assert_opaque "$backend_assets/apple-touch-icon.png"

for name in not-found server-error offline; do
    file=$backend_assets/miuno/illustrations/$name.webp
    require_file "$file"
    assert_dimension "$file" 800x600
done

for size in 16x16 32x32 48x48; do
    magick identify -format '%wx%h\n' "$backend_assets/favicon.ico" |
        grep -Fxq "$size" || fail "favicon.ico is missing $size"
done

printf 'miuno-brand: logo, name, instance assets and retired client surface are valid\n'
