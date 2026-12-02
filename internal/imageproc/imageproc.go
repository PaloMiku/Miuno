/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package imageproc scales the pictures of the drive.
//
// The upstream backend scales the pictures with the library of the images of
// Node, which makes a thumbnail of every picture and, when the picture is too
// big for the public preview, a copy of it. This port scales the pictures with
// the kernel of the three lobes, the way that library scales them, and writes
// the pictures down in the formats the standard library of Go knows.
package imageproc

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
)

// The size of the thumbnail.
//
// The rules are the ones of the upstream backend, which makes a thumbnail that
// fits inside four hundred ninety eight pixels wide and four hundred twenty
// two pixels high.
const (
	thumbnailWidth  = 498
	thumbnailHeight = 422
)

// The size of the copy for the public preview.
//
// The rules are the ones of the upstream backend, which makes a copy that fits
// inside two thousand and forty eight pixels.
const (
	webpublicWidth  = 2048
	webpublicHeight = 2048
)

// The quality of the pictures of the JPEG.
//
// The rules are the ones of the upstream backend, which writes its pictures of
// the WebP with the quality of seventy seven.
const jpegQuality = 85

// Thumbnail makes the thumbnail of a picture.
//
// The rules are the ones of the upstream backend: the picture is made to fit
// inside the size of the thumbnail, and it is not made bigger when it is
// smaller than that.
//
// The upstream backend writes the thumbnail down in the format of the WebP,
// which the standard library of Go cannot write. The port writes it down in the
// format of the PNG when the picture holds a transparency, and in the format
// of the JPEG when it does not.
//
// It returns the contents of the thumbnail and the kind of them.
func Thumbnail(picture image.Image, mime string) ([]byte, string, error) {
	return Encode(Resize(picture, thumbnailWidth, thumbnailHeight, false), mime)
}

// Webpublic makes the copy of a picture for the public preview.
//
// The rules are the ones of the upstream backend: the copy is made to fit
// inside the size of the preview, and it is not made bigger when the picture
// is smaller than that.
//
// It returns the contents of the copy and the kind of them.
func Webpublic(picture image.Image, mime string) ([]byte, string, error) {
	return Encode(Resize(picture, webpublicWidth, webpublicHeight, false), mime)
}

// NeedsWebpublic reports whether a picture needs a copy for the public
// preview.
//
// The rules are the ones of the upstream backend: a picture that is bigger than
// the size of the copy needs one. The upstream backend also makes a copy of a
// picture that holds the data of the camera, and the port cannot read that
// data.
func NeedsWebpublic(picture image.Image) bool {
	if picture == nil {
		return false
	}
	bounds := picture.Bounds()
	return bounds.Dx() > webpublicWidth || bounds.Dy() > webpublicHeight
}

// Convert scales a picture and writes it down.
//
// The width and the height are the size the picture is made to fit inside. A
// width or a height of zero means that the picture is made to fit inside the
// other one alone, the way the library of the images of the upstream backend
// makes it when only one of them is named.
//
// The picture is not made bigger when it is smaller than the size.
//
// It returns the contents of the picture and the kind of them.
func Convert(picture image.Image, mime string, width, height int) ([]byte, string, error) {
	return Encode(Resize(picture, width, height, false), mime)
}

// Encode writes a picture down.
//
// The kind of the picture follows the kind of the source: a picture of the PNG
// and a picture that holds a transparency are written down as a picture of the
// PNG, and any other picture is written down as a picture of the JPEG.
func Encode(picture *image.NRGBA, mime string) ([]byte, string, error) {
	if mime == "image/png" || hasTransparency(picture) {
		var buffer bytes.Buffer
		if err := png.Encode(&buffer, picture); err != nil {
			return nil, "", fmt.Errorf("imageproc: write the picture: %w", err)
		}
		return buffer.Bytes(), "image/png", nil
	}

	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, picture, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, "", fmt.Errorf("imageproc: write the picture: %w", err)
	}
	return buffer.Bytes(), "image/jpeg", nil
}

// hasTransparency reports whether a picture holds a transparency.
//
// A picture of the PNG is written as a picture of the PNG: the format keeps
// the transparency of the source, and the JPEG does not. The pixels of a
// picture of eight bits per channel hold a byte of the transparency after
// every three bytes of the colour, so the check walks the buffer rather than
// the picture, and it walks it once rather than twice.
func hasTransparency(picture *image.NRGBA) bool {
	for i := 3; i < len(picture.Pix); i += 4 {
		if picture.Pix[i] != 0xff {
			return true
		}
	}
	return false
}
