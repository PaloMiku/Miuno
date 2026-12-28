/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package imagesize reads the size of a picture.
//
// The upstream backend reads the size of the pictures of the drive with the
// library of the sizes of the pictures, and the port reads it the same way for
// the pictures the standard library of Go does not know.
//
// The rules are the ones of that library: the size of a picture of the SVG is
// read from the width and the height of it or from the box of the view of it,
// and the size of the other pictures is read from the head of the file.
package imagesize

import (
	"bytes"
	"image"
	"io"

	"github.com/gen2brain/avif"
	"github.com/sergeymakinen/go-bmp"
	"github.com/sergeymakinen/go-ico"
	"golang.org/x/image/tiff"

	_ "image/gif"  // the decoder of the size of a GIF
	_ "image/jpeg" // the decoder of the size of a JPEG
	_ "image/png"  // the decoder of the size of a PNG

	_ "github.com/kolesa-team/go-webp/v2/webp" // the decoder of the size of a WebP
)

// Size holds the size of a picture.
type Size struct {
	// Width is the width of the picture.
	Width int
	// Height is the height of the picture.
	Height int
	// Units are the units of the size, the way the library of the sizes of the
	// pictures of the upstream backend names them.
	Units string
	// Orientation is the way the picture is turned around, the way the library
	// of the sizes of the pictures of the upstream backend names it. It is
	// nothing when the picture tells nothing of the way it is turned around.
	Orientation *int
}

// The units of the size of a picture.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which names the units of the size of a picture of the SVG
// after the end of the text of the size.
const (
	// UnitsPixel are the units of a size in the pixels.
	UnitsPixel = "px"
)

// Of returns the size of a picture of the kind.
//
// The head holds the beginning of the file, and the archive holds the whole of
// it, for the kinds that need it.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which knows the pictures of the SVG, of the BMP, of the
// icon, of the photo of the photo shop, of the TIFF and of the pictures of the
// AVIF and of the HEIF.
func Of(mime string, head []byte, archive io.ReaderAt, size int64) (Size, bool) {
	switch mime {
	case "image/png", "image/apng", "image/gif", "image/webp":
		return sizeOfPicture(bytes.NewReader(head))
	case "image/jpeg":
		return sizeOfJPEG(head)
	case "image/svg+xml":
		return sizeOfSVG(head)
	case "image/bmp":
		return sizeOfConfig(bmp.DecodeConfig(pictureReader(head, archive, size)))
	case "image/x-icon":
		return sizeOfConfig(ico.DecodeConfig(pictureReader(head, archive, size)))
	case "image/vnd.adobe.photoshop":
		return sizeOfPSD(head)
	case "image/tiff":
		return sizeOfConfig(tiff.DecodeConfig(pictureReader(head, archive, size)))
	case "image/avif", "image/heic", "image/heif", "image/heic-sequence", "image/heif-sequence":
		return sizeOfConfig(avif.DecodeConfig(pictureReader(head, archive, size)))
	}

	return Size{}, false
}

// pictureReader returns a reader over the whole picture.
//
// The archive holds the whole of the file when the caller has one, and the
// head holds enough of it otherwise.
func pictureReader(head []byte, archive io.ReaderAt, size int64) io.Reader {
	if archive != nil && size > 0 {
		return io.NewSectionReader(archive, 0, size)
	}

	return bytes.NewReader(head)
}

// sizeOfPicture returns the size of a picture that the standard library of Go
// knows.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which reads the size of the picture from the head of it.
func sizeOfPicture(reader io.Reader) (Size, bool) {
	config, _, err := image.DecodeConfig(reader)
	return sizeOfConfig(config, err)
}

func sizeOfConfig(config image.Config, err error) (Size, bool) {
	if err != nil {
		return Size{}, false
	}

	return Size{Width: config.Width, Height: config.Height, Units: UnitsPixel}, true
}

// uint16At returns the number of the bytes of the file at the offset, read the
// way the name of the order says.
func uint16At(data []byte, offset int, bigEndian bool) int {
	if offset < 0 || offset+2 > len(data) {
		return 0
	}
	if bigEndian {
		return int(data[offset])<<8 | int(data[offset+1])
	}
	return int(data[offset]) | int(data[offset+1])<<8
}

// uint32At returns the number of the bytes of the file at the offset, read the
// way the name of the order says.
func uint32At(data []byte, offset int, bigEndian bool) int64 {
	if offset < 0 || offset+4 > len(data) {
		return 0
	}
	if bigEndian {
		return int64(data[offset])<<24 | int64(data[offset+1])<<16 |
			int64(data[offset+2])<<8 | int64(data[offset+3])
	}
	return int64(data[offset]) | int64(data[offset+1])<<8 |
		int64(data[offset+2])<<16 | int64(data[offset+3])<<24
}
