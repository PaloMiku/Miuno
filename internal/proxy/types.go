/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package proxy

import (
	"github.com/PaloMiku/miuno/internal/filetype"
)

// convertibleImage holds the kinds of the contents that the library of the
// images of the upstream backend may read.
//
// The rules are the ones of the sharp-convertible-image-with-bmp of the
// upstream backend.
var convertibleImage = map[string]bool{
	"image/jpeg":             true,
	"image/tiff":             true,
	"image/png":              true,
	"image/gif":              true,
	"image/apng":             true,
	"image/vnd.mozilla.apng": true,
	"image/webp":             true,
	"image/avif":             true,
	"image/svg+xml":          true,
	"image/x-icon":           true,
	"image/bmp":              true,
}

// animationConvertibleImage holds the kinds of the contents that the library of
// the images of the upstream backend may read and turn into a picture that
// does not move.
//
// The rules are the ones of the sharp-animation-convertible-image-with-bmp of
// the upstream backend, which holds no picture that moves of the PNG.
var animationConvertibleImage = map[string]bool{
	"image/jpeg":    true,
	"image/tiff":    true,
	"image/png":     true,
	"image/gif":     true,
	"image/webp":    true,
	"image/avif":    true,
	"image/svg+xml": true,
	"image/x-icon":  true,
	"image/bmp":     true,
}

// isBrowserSafe reports whether the browser may show a file of the kind.
//
// The rules are the ones of the FILE_TYPE_BROWSERSAFE of the upstream backend.
func isBrowserSafe(mime string) bool {
	return filetype.IsBrowserSafe(mime)
}

// isConvertibleImage reports whether the library of the images of the upstream
// backend may read a file of the kind.
//
// The rules are the ones of the sharp-convertible-image-with-bmp of the
// upstream backend.
func isConvertibleImage(mime string) bool {
	return convertibleImage[mime]
}

// isAnimationConvertibleImage reports whether the library of the images of the
// upstream backend may read a file of the kind and turn it into a picture that
// does not move.
//
// The rules are the ones of the sharp-animation-convertible-image-with-bmp of
// the upstream backend.
func isAnimationConvertibleImage(mime string) bool {
	return animationConvertibleImage[mime]
}
