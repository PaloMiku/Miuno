/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package imagesize

// The number of the piece of the way a picture is turned around.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which reads the piece of the way the picture is turned
// around from the list of the pieces of the data of the EXIF of it.
const exifTagOrientation = 0x0112

// tiffTypeShort is the kind of a piece of the EXIF that holds a number of sixteen bits.
const tiffTypeShort = 3

// The name of the data of the EXIF at the beginning of a segment of a picture
// of the JPEG.
const exifSignature = "Exif\x00\x00"

// sizeOfJPEG returns the size of a picture of the JPEG.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which walks the segments of the picture and reads the size
// of it from the segment of the shape of it.
func sizeOfJPEG(head []byte) (Size, bool) {
	// The first mark of the file must be the beginning of the picture.
	if len(head) < 2 || head[0] != 0xff || head[1] != 0xd8 {
		return Size{}, false
	}

	offset := 2
	var orientation *int

	for {
		// The marks of the segments begin with the mark of the beginning of
		// them.
		for {
			if offset+1 >= len(head) {
				return Size{}, false
			}
			if head[offset] != 0xff {
				offset++
				continue
			}
			offset++
			break
		}

		code := head[offset]
		offset++

		// The marks of the padding of a segment follow one another.
		for code == 0xff {
			if offset >= len(head) {
				return Size{}, false
			}
			code = head[offset]
			offset++
		}

		var length int
		switch {
		case (code >= 0xd0 && code <= 0xd9) || code == 0x01:
			// The marks that stand alone hold no data.
			length = 0
		case code >= 0xc0 && code <= 0xfe:
			if offset+2 > len(head) {
				return Size{}, false
			}
			length = uint16At(head, offset, true) - 2
			offset += 2
		default:
			// The mark is one that the library of the upstream backend does
			// not know.
			return Size{}, false
		}

		// The end of the data of the picture.
		if code == 0xd9 || code == 0xda {
			return Size{}, false
		}

		// The segment of the EXIF holds the way the picture is turned around.
		if code == 0xe1 && length >= 10 && offset+6 <= len(head) &&
			string(head[offset:offset+6]) == exifSignature {
			orientation = orientationOfEXIF(head[offset+6 : offset+length])
		}

		// The segment of the shape of the picture holds its size.
		if length >= 5 && code >= 0xc0 && code <= 0xcf &&
			code != 0xc4 && code != 0xc8 && code != 0xcc {
			if offset+length > len(head) {
				return Size{}, false
			}

			return Size{
				Width:       uint16At(head, offset+3, true),
				Height:      uint16At(head, offset+1, true),
				Units:       UnitsPixel,
				Orientation: orientation,
			}, true
		}

		offset += length
		if offset > len(head) {
			return Size{}, false
		}
	}
}

// orientationOfEXIF returns the way a picture is turned around, read from the
// data of the EXIF of it.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which reads the list of the pieces of the data of the EXIF
// and which looks for the piece of the way the picture is turned around in it.
func orientationOfEXIF(data []byte) *int {
	if len(data) < 8 {
		return nil
	}

	bigEndian := data[0] == 'M'
	if (bigEndian && data[1] != 'M') || (!bigEndian && (data[0] != 'I' || data[1] != 'I')) {
		return nil
	}

	if uint16At(data, 2, bigEndian) != 42 {
		return nil
	}

	offset := int(uint32At(data, 4, bigEndian))
	if offset+2 > len(data) {
		return nil
	}

	count := uint16At(data, offset, bigEndian)
	for index := range count {
		at := offset + 2 + index*12
		if at+12 > len(data) {
			return nil
		}

		if uint16At(data, at, bigEndian) != exifTagOrientation {
			continue
		}

		if uint16At(data, at+2, bigEndian) != tiffTypeShort {
			return nil
		}

		value := uint16At(data, at+8, bigEndian)
		return &value
	}

	return nil
}
