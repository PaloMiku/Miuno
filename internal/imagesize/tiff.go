/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package imagesize

import (
	"io"
)

// The numbers of the pieces of the head of the list of the pieces of a
// picture of the TIFF.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which reads the number of the pieces of the list and the
// pieces of the list themselves.
const (
	// tiffTagWidth is the number of the piece of the width of the picture.
	tiffTagWidth = 256
	// tiffTagHeight is the number of the piece of the height of the picture.
	tiffTagHeight = 257
	// tiffTypeShort is the number of the kind of the piece of a number of
	// sixteen bits.
	tiffTypeShort = 3
	// tiffTypeLong is the number of the kind of the piece of a number of
	// thirty two bits.
	tiffTypeLong = 4
)

// sizeOfTIFF returns the size of a picture of the TIFF.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which reads the size of the picture from the list of the
// pieces of it.
func sizeOfTIFF(head []byte, archive io.ReaderAt, _ int64) (Size, bool) {
	if len(head) < 8 {
		return Size{}, false
	}

	bigEndian := head[0] == 'M'
	if (bigEndian && (head[1] != 'M' || head[2] != 0x00 || head[3] != 0x2a)) ||
		(!bigEndian && (head[0] != 'I' || head[1] != 'I' || head[2] != 0x2a || head[3] != 0x00)) {
		return Size{}, false
	}

	// The list of the pieces of the picture lies at the place the head of the
	// picture names.
	offset := uint32At(head, 4, bigEndian)
	if offset < 8 {
		return Size{}, false
	}

	// The number of the pieces of the list.
	count := uint16At(head, int(offset), bigEndian)
	if count == 0 {
		return Size{}, false
	}

	// The pieces of the list may lie past the head of the file, and the port
	// reads them from the file itself then.
	contents := head
	at := int(offset)
	if at+2+count*12 > len(contents) {
		if archive == nil {
			return Size{}, false
		}
		contents = make([]byte, 2+count*12)
		if _, err := archive.ReadAt(contents, offset); err != nil && err != io.EOF {
			return Size{}, false
		}
		at = 0
	}

	width, height := 0, 0
	for index := range count {
		piece := at + 2 + index*12
		if piece+12 > len(contents) {
			return Size{}, false
		}

		switch uint16At(contents, piece, bigEndian) {
		case tiffTagWidth:
			width = tiffValue(contents, piece, bigEndian)
		case tiffTagHeight:
			height = tiffValue(contents, piece, bigEndian)
		}
	}

	if width == 0 || height == 0 {
		return Size{}, false
	}

	return Size{Width: width, Height: height, Units: UnitsPixel}, true
}

// tiffValue returns the number that the piece of a picture of the TIFF holds.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which reads the pieces of the list only when they hold
// one number of sixteen bits or of thirty two bits.
func tiffValue(contents []byte, at int, bigEndian bool) int {
	kind := uint16At(contents, at+2, bigEndian)
	values := uint32At(contents, at+4, bigEndian)

	if values != 1 || (kind != tiffTypeShort && kind != tiffTypeLong) {
		return 0
	}

	if kind == tiffTypeShort {
		return uint16At(contents, at+8, bigEndian)
	}

	return int(uint32At(contents, at+8, bigEndian))
}
