/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package imageproc scales the pictures of the drive.
//
// The upstream backend scales the pictures with the library of the images of
// Node, which makes a thumbnail of every picture and, when the picture is too
// big for the public preview, a copy of it. This port scales the pictures with
// the kernel of the three lobes, the way that library scales them, and writes
// the pictures down in the format of the WebP.
package imageproc

import (
	"bytes"
	"fmt"
	"image"
	"image/png"

	"github.com/kolesa-team/go-webp/v2/encoder"
	"github.com/kolesa-team/go-webp/v2/webp"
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

// The quality of the pictures of the WebP.
//
// The rules are the ones of the upstream backend, which writes its pictures of
// the WebP with the quality of seventy seven.
const webpQuality = 77

// Thumbnail makes the thumbnail of a picture.
//
// The rules are the ones of the upstream backend: the picture is made to fit
// inside the size of the thumbnail, and it is not made bigger when it is
// smaller than that.
//
// It returns the contents of the thumbnail and the kind of them.
func Thumbnail(picture image.Image) ([]byte, string, error) {
	return Encode(Resize(picture, thumbnailWidth, thumbnailHeight, false))
}

// Webpublic makes the copy of a picture for the public preview.
//
// The rules are the ones of the upstream backend: the copy is made to fit
// inside the size of the preview, and it is not made bigger when the picture
// is smaller than that.
//
// It returns the contents of the copy and the kind of them.
func Webpublic(picture image.Image) ([]byte, string, error) {
	return Encode(Resize(picture, webpublicWidth, webpublicHeight, false))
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

// Encode writes a picture down as a picture of the WebP.
func Encode(picture *image.NRGBA) ([]byte, string, error) {
	options, err := encoder.NewLossyEncoderOptions(encoder.PresetDefault, webpQuality)
	if err != nil {
		return nil, "", fmt.Errorf("imageproc: prepare the WebP options: %w", err)
	}

	var buffer bytes.Buffer
	if err := webp.Encode(&buffer, picture, options); err != nil {
		return nil, "", fmt.Errorf("imageproc: write the picture: %w", err)
	}
	return buffer.Bytes(), "image/webp", nil
}

// PNG writes a picture down as a picture of the PNG.
func PNG(picture *image.NRGBA) ([]byte, string, error) {
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, picture); err != nil {
		return nil, "", fmt.Errorf("imageproc: write the picture: %w", err)
	}
	return buffer.Bytes(), "image/png", nil
}
