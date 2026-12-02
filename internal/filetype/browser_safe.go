/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package filetype

// browserSafe holds the kinds of the contents that the browser may show.
//
// The rules are the ones of the FILE_TYPE_BROWSERSAFE of the upstream backend:
// the pictures, the sounds and the pictures of the movies that the browser
// knows, and nothing else.
var browserSafe = map[string]bool{
	// The pictures.
	"image/png":    true,
	"image/gif":    true,
	"image/jpeg":   true,
	"image/webp":   true,
	"image/avif":   true,
	"image/apng":   true,
	"image/bmp":    true,
	"image/tiff":   true,
	"image/x-icon": true,

	// The sounds of the OggS.
	"audio/opus":      true,
	"video/ogg":       true,
	"audio/ogg":       true,
	"application/ogg": true,

	// The sounds and the pictures of the format of the media of the ISO.
	"video/quicktime": true,
	"video/mp4":       true,
	"audio/mp4":       true,
	"video/x-m4v":     true,
	"audio/x-m4a":     true,
	"video/3gpp":      true,
	"video/3gpp2":     true,

	"video/mpeg": true,
	"audio/mpeg": true,

	"video/webm": true,
	"audio/webm": true,

	"audio/aac": true,

	// The sounds of the FLAC and of the wave.
	"audio/flac":     true,
	"audio/wav":      true,
	"audio/x-flac":   true,
	"audio/vnd.wave": true,
}

// IsBrowserSafe reports whether the browser may show a file of the kind.
//
// The rules are the ones of the FILE_TYPE_BROWSERSAFE of the upstream backend.
func IsBrowserSafe(mime string) bool {
	return browserSafe[mime]
}
