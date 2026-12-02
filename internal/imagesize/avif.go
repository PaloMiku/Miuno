/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package imagesize

import (
	"io"
)

// The names of the boxes of the file of the base media file format.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which reads the boxes of the file of the picture.
const (
	boxMeta = "meta"
	boxMdat = "mdat"
	boxIprp = "iprp"
	boxIpco = "ipco"
	boxIspe = "ispe"
	boxFtyp = "ftyp"
)

// sizeOfAVIF returns the size of a picture of the AVIF or of the HEIF.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which reads the size of the picture from the box of the
// size of it, and which keeps the biggest of the sizes of the file.
func sizeOfAVIF(head []byte, archive io.ReaderAt, size int64) (Size, bool) {
	// The file of the picture of the AVIF begins with the box of the kind of
	// it, and the box of the data of the picture lies behind it.
	if len(head) < 12 || string(head[4:8]) != boxFtyp {
		return Size{}, false
	}

	offset := int64(0)
	for {
		box, ok := boxAt(head, archive, size, offset)
		if !ok {
			return Size{}, false
		}
		offset = box.end

		if box.kind == boxMdat {
			// The data of the picture lies before the data of the file, so the
			// data of the file lies behind it.
			return Size{}, false
		}
		if box.kind != boxMeta {
			continue
		}

		sizes := sizesOfMeta(box.contents)
		if len(sizes) == 0 {
			return Size{}, false
		}

		width, height := biggestSize(sizes)
		return Size{Width: width, Height: height, Units: UnitsPixel}, true
	}
}

// A box of the file of the base media file format.
type box struct {
	// kind is the name of the box.
	kind string
	// contents holds the bytes of the body of the box.
	contents []byte
	// end is the place of the file that lies behind the box.
	end int64
}

// boxAt reads the box of the file of the base media file format at the offset.
func boxAt(_ []byte, archive io.ReaderAt, size int64, offset int64) (box, bool) {
	if offset+8 > size {
		return box{}, false
	}

	header := make([]byte, 8)
	if _, err := archive.ReadAt(header, offset); err != nil && err != io.EOF {
		return box{}, false
	}

	length := uint32At(header, 0, true)
	kind := string(header[4:8])

	if length < 8 {
		return box{}, false
	}
	if length == 0 {
		// The box lies until the end of the file.
		length = size - offset
	}
	if offset+length > size {
		return box{}, false
	}

	contents := make([]byte, length-8)
	if _, err := archive.ReadAt(contents, offset+8); err != nil && err != io.EOF {
		return box{}, false
	}

	return box{kind: kind, contents: contents, end: offset + length}, true
}

// sizesOfMeta returns the sizes of the pictures of the box of the data of a
// file of the base media file format.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which looks for the box of the size of the picture in the
// box of the properties of the pictures.
func sizesOfMeta(contents []byte) []Size {
	// The box of the data of the file begins with the version and the marks
	// of it.
	if len(contents) < 4 {
		return nil
	}

	var sizes []Size
	for offset := 4; offset+8 <= len(contents); {
		length := int(uint32At(contents, offset, true))
		kind := string(contents[offset+4 : offset+8])

		if length < 8 || offset+length > len(contents) {
			break
		}

		if kind == boxIprp {
			sizes = append(sizes, sizesOfIprp(contents[offset+8:offset+length])...)
		}

		offset += length
	}

	return sizes
}

// sizesOfIprp returns the sizes of the pictures of the box of the properties of
// the pictures of a file of the base media file format.
func sizesOfIprp(contents []byte) []Size {
	var sizes []Size
	for offset := 0; offset+8 <= len(contents); {
		length := int(uint32At(contents, offset, true))
		kind := string(contents[offset+4 : offset+8])

		if length < 8 || offset+length > len(contents) {
			break
		}

		if kind == boxIpco {
			sizes = append(sizes, sizesOfIpco(contents[offset+8:offset+length])...)
		}

		offset += length
	}

	return sizes
}

// sizesOfIpco returns the sizes of the pictures of the box of the properties of
// the pictures.
func sizesOfIpco(contents []byte) []Size {
	var sizes []Size
	for offset := 0; offset+8 <= len(contents); {
		length := int(uint32At(contents, offset, true))
		kind := string(contents[offset+4 : offset+8])

		if length < 8 || offset+length > len(contents) {
			break
		}

		if kind == boxIspe && length >= 20 {
			sizes = append(sizes, Size{
				Width:  int(uint32At(contents, offset+8+4, true)),
				Height: int(uint32At(contents, offset+8+8, true)),
				Units:  UnitsPixel,
			})
		}

		offset += length
	}

	return sizes
}

// biggestSize returns the biggest of the sizes.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which keeps the picture of the biggest width and the
// picture of the biggest height, and which keeps the first of them when the
// width of the first is the height of the second.
func biggestSize(sizes []Size) (int, int) {
	widest, tallest := sizes[0], sizes[0]

	for _, size := range sizes {
		if size.Width > widest.Width || (size.Width == widest.Width && size.Height > widest.Height) {
			widest = size
		}
		if size.Height > tallest.Height || (size.Height == tallest.Height && size.Width > tallest.Width) {
			tallest = size
		}
	}

	if widest.Width > tallest.Height ||
		(widest.Width == tallest.Height && widest.Height > tallest.Width) {
		return widest.Width, widest.Height
	}

	return tallest.Width, tallest.Height
}
