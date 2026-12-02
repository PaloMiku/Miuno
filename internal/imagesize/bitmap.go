/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package imagesize

// sizeOfBMP returns the size of a picture of the BMP.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which reads the size of the picture from the head of it,
// and which takes the height of it for its size when the picture is turned
// upside down.
func sizeOfBMP(head []byte) (Size, bool) {
	if len(head) < 26 {
		return Size{}, false
	}

	if head[0] != 'B' || head[1] != 'M' {
		return Size{}, false
	}

	headerSize := uint32At(head, 14, false)

	var width, height int64
	switch {
	case headerSize == 12:
		// The head of the second version of the BMP
		width = int64(int16(uint16At(head, 18, false)))
		height = int64(int16(uint16At(head, 20, false)))
	case headerSize > 12:
		// The head of the third version of the BMP and of the ones after it
		width = int64(int32(uint32At(head, 18, false)))
		height = int64(int32(uint32At(head, 22, false)))
	default:
		return Size{}, false
	}

	if height < 0 {
		height = -height
	}

	return Size{Width: int(width), Height: int(height), Units: UnitsPixel}, true
}

// sizeOfICO returns the size of a picture of the icon.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which reads the size of every picture of the icon and
// which keeps the biggest of them.
func sizeOfICO(head []byte) (Size, bool) {
	if len(head) < 6 {
		return Size{}, false
	}

	header := uint16At(head, 0, false)
	kind := uint16At(head, 2, false)
	count := uint16At(head, 4, false)

	if header != 0 || kind != 1 || count == 0 {
		return Size{}, false
	}

	if len(head) < 6+count*16 {
		return Size{}, false
	}

	width, height := 0, 0
	for index := range count {
		at := 6 + index*16
		// A picture of the icon of no size is a picture of the size of two
		// hundred and fifty six pixels.
		pictureWidth := int(head[at])
		if pictureWidth == 0 {
			pictureWidth = 256
		}
		pictureHeight := int(head[at+1])
		if pictureHeight == 0 {
			pictureHeight = 256
		}

		if pictureWidth > width || pictureHeight > height {
			width, height = pictureWidth, pictureHeight
		}
	}

	return Size{Width: width, Height: height, Units: UnitsPixel}, true
}

// sizeOfPSD returns the size of a picture of the photo shop.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which reads the size of the picture from the head of it.
func sizeOfPSD(head []byte) (Size, bool) {
	if len(head) < 6+16 {
		return Size{}, false
	}

	if string(head[:6]) != "8BPS\x00\x01" {
		return Size{}, false
	}

	return Size{
		Width:  int(uint32At(head, 6+12, true)),
		Height: int(uint32At(head, 6+8, true)),
		Units:  UnitsPixel,
	}, true
}
