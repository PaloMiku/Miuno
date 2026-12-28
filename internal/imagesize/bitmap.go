/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package imagesize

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
