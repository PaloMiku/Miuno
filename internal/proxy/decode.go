/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package proxy

import (
	"bytes"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"net/http"

	"github.com/kolesa-team/go-webp/v2/decoder"
	"github.com/kolesa-team/go-webp/v2/webp"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"

	"github.com/PaloMiku/miuno/internal/imageproc"
)

// maximumSVGSide is the biggest side of the picture the port draws of a
// drawing of the vector.
//
// The value is the one of the upstream backend, which draws an SVG at 2048 by
// 2048 at most.
const maximumSVGSide = 2048

// decode reads the picture of a file.
//
// The rules are the ones of the library of the images of the upstream backend,
// which reads the pictures of the PNG, of the JPEG, of the GIF, of the BMP, of
// the TIFF, of the WebP, of the AVIF, of the icon of the Windows and of the
// vector.
//
// The vector is drawn by the port itself, which runs no script of the drawing,
// the way the upstream backend draws it rather than handing it to the browser.
func decode(file *File) (image.Image, error) {
	reader := bytes.NewReader(file.Data)

	var (
		picture image.Image
		err     error
	)

	switch file.Mime {
	case "image/png", "image/apng", "image/vnd.mozilla.apng":
		picture, err = png.Decode(reader)
	case "image/jpeg":
		picture, err = jpeg.Decode(reader)
	case "image/gif":
		picture, err = gif.Decode(reader)
	case "image/bmp":
		picture, err = bmp.Decode(reader)
	case "image/tiff":
		picture, err = tiff.Decode(reader)
	case "image/webp":
		picture, err = webp.Decode(reader, &decoder.Options{})
	case "image/svg+xml":
		return decodeSVG(file.Data)
	case "image/avif", "image/x-icon", "image/vnd.microsoft.icon":
		return imageproc.Decode(file.Mime, reader)
	default:
		return nil, unexpectedMime()
	}

	if err != nil {
		return nil, err
	}

	return picture, nil
}

// decodeSVG draws the picture of a drawing of the vector.
//
// It draws the drawing at its own size, or at the biggest size the upstream
// backend draws it at when the drawing is bigger. A drawing that the port
// cannot read is a picture of a kind that nothing knows, which is what the
// upstream backend answers for a drawing that the library of it cannot read.
func decodeSVG(data []byte) (picture image.Image, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			picture = nil
			err = unexpectedMime()
		}
	}()

	icon, err := oksvg.ReadIconStream(bytes.NewReader(data), oksvg.IgnoreErrorMode)
	if err != nil {
		return nil, unexpectedMime()
	}

	width, height := icon.ViewBox.W, icon.ViewBox.H
	if width <= 0 || height <= 0 {
		width, height = 512, 512
	}

	scale := math.Min(1, maximumSVGSide/math.Max(width, height))
	width = math.Max(1, math.Ceil(width*scale))
	height = math.Max(1, math.Ceil(height*scale))

	icon.SetTarget(0, 0, width, height)

	target := image.NewNRGBA(image.Rect(0, 0, int(width), int(height)))
	raster := rasterx.NewDasher(int(width), int(height), rasterx.NewScannerGV(int(width), int(height), target, target.Bounds()))
	icon.Draw(raster, 1)

	return target, nil
}

// unexpectedMime is the failure of a picture of a kind that nothing can read.
func unexpectedMime() error {
	return &StatusError{
		StatusCode: http.StatusNotFound,
		Message:    "Unexpected mime",
	}
}
