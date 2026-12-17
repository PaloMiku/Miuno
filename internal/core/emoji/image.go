/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package emoji

// IsImageType reports whether the kind of the contents belongs to an image
// that the instance accepts as the image of a custom emoji.
//
// The rules are the ones of the upstream const.js, which names the kinds of the
// images the drive holds. Every entry that takes an image of an emoji checks it
// with this rule.
func IsImageType(kind string) bool {
	for _, candidate := range []string{
		"image/png",
		"image/gif",
		"image/jpeg",
		"image/webp",
		"image/avif",
		"image/apng",
		"image/bmp",
		"image/tiff",
		"image/x-icon",
	} {
		if kind == candidate {
			return true
		}
	}
	return false
}
