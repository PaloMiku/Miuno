#!/usr/bin/env bash
# SPDX-FileCopyrightText: misskey-go contributors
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
# identity in the two colours the welcome screen uses. Misskey protocol
# identifiers and the AGPL notices are deliberately accepted for compatibility.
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
command -v sha256sum >/dev/null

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

required=(
    "$frontend_assets/about-icon.png"
    "$frontend_assets/miuno-wordmark.png"
    "$frontend_assets/miuno-wordmark-white.png"
    "$frontend_assets/miuno/brand/symbol.svg"
    "$frontend_assets/misskey.svg"
)
for file in "${required[@]}"; do
    require_file "$file"
done

assert_dimension "$frontend_assets/about-icon.png" 256x256
assert_dimension "$frontend_assets/miuno-wordmark.png" 640x177
assert_dimension "$frontend_assets/miuno-wordmark-white.png" 640x177

expected_icon_hash=e43d7ed4930a4377e8e33a07fd6c55110e31f81e914927b2bfea6ad7cddb1966
actual_icon_hash=$(sha256sum "$frontend_assets/about-icon.png" | cut -d ' ' -f 1)
test "$actual_icon_hash" = "$expected_icon_hash" ||
    fail "about-icon.png geometry source changed without a visual identity review"

# The welcome screen and the QR page import misskey.svg by its upstream name,
# so the file holds the Miuno wordmark instead of the Misskey wordmark.
rg -q 'data:image/png;base64' "$frontend_assets/misskey.svg" ||
    fail "misskey.svg does not carry the Miuno wordmark"
rg -q 'width="640" height="177"' "$frontend_assets/misskey.svg" ||
    fail "misskey.svg does not carry the Miuno wordmark dimensions"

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
