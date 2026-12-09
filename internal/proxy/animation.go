/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package proxy

import (
	"bytes"
	"encoding/binary"
	"image/gif"
)

// isAnimated reports whether the picture moves.
//
// The kinds of the pictures that the browser shows as an animation are the GIF
// of more than one frame, the PNG of the animation, and the WebP of the
// animation.
func isAnimated(file *File) bool {
	if file == nil || len(file.Data) == 0 {
		return false
	}

	switch file.Mime {
	case "image/gif":
		picture, err := gif.DecodeAll(bytes.NewReader(file.Data))
		if err != nil {
			return false
		}
		return len(picture.Image) > 1
	case "image/png":
		return pngHasAnimation(file.Data)
	case "image/webp":
		return webpHasAnimation(file.Data)
	}

	return false
}

// pngHasAnimation reports whether the picture of the PNG moves.
//
// An animated PNG holds the chunk of the control of the animation (acTL) ahead
// of the first chunk of the picture (IDAT).
func pngHasAnimation(data []byte) bool {
	const signature = 8
	if len(data) < signature || !bytes.Equal(data[:signature], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}) {
		return false
	}

	for offset := signature; offset+8 <= len(data); {
		length := int(binary.BigEndian.Uint32(data[offset:]))
		kind := string(data[offset+4 : offset+8])

		switch kind {
		case "acTL":
			return true
		case "IDAT", "IEND":
			return false
		}

		if length <= 0 {
			return false
		}
		offset += 12 + length
	}

	return false
}

// webpHasAnimation reports whether the picture of the WebP moves.
//
// An animated WebP holds the chunk of the animation (ANIM), and the flags of
// the chunk of the extension (VP8X) name the animation as well.
func webpHasAnimation(data []byte) bool {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return false
	}

	for offset := 12; offset+8 <= len(data); {
		kind := string(data[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(data[offset+4:]))

		switch kind {
		case "ANIM":
			return true
		case "VP8X":
			if offset+8 < len(data) && data[offset+8]&0x02 != 0 {
				return true
			}
		}

		if size <= 0 {
			return false
		}
		offset += 8 + size + size%2
	}

	return false
}
