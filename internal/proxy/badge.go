/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package proxy

import (
	"context"
	"image"
	"math"
	"net/http"

	"github.com/PaloMiku/miuno/internal/imageproc"
)

// The rules of the mark of an account.
//
// The rules are the ones of the processBadge of the FileServerProxyHandler of
// the upstream backend.
const (
	// badgeSize is the side of the square of the mark of an account.
	badgeSize = 96
	// badgeContrast is the contrast of the mark of an account.
	badgeContrast = 1.75
	// badgeEntropyLimit is the variety below which a picture holds no mark.
	badgeEntropyLimit = 0.1
)

// convertToBadge makes the mark of an account.
//
// The rules are the ones of the processBadge of the FileServerProxyHandler of
// the upstream backend: the picture is made to fit inside a square, it is put
// in the middle of it, it is turned into shades of grey, the shades of it are
// spread over the whole range of the shades, the contrast of them is made
// stronger, and a picture of little variety holds no mark.
func convertToBadge(ctx context.Context, file *File) (*Result, error) {
	picture, err := decode(ctx, file)
	if err != nil {
		return nil, err
	}

	shades := shadesOf(squareOf(picture))

	// The shades are spread over the whole range of the shades, and the
	// contrast of them is made stronger around the middle of the range.
	shades = spread(shades)
	for i := range shades {
		shades[i] = clamp(float64(shades[i])*badgeContrast + (128 - 128*badgeContrast))
	}

	// A picture of little variety holds no mark.
	if entropy(shades) < badgeEntropyLimit {
		return nil, &StatusError{
			StatusCode: http.StatusNotFound,
			Message:    "Skip to provide badge",
		}
	}

	// The mark is put on black, for the marks of the accounts to be of one
	// shape.
	out := image.NewNRGBA(image.Rect(0, 0, badgeSize, badgeSize))
	for i, shade := range shades {
		out.Pix[i*4] = shade
		out.Pix[i*4+1] = shade
		out.Pix[i*4+2] = shade
		out.Pix[i*4+3] = 0xff
	}

	data, kind, err := imageproc.PNG(out)
	if err != nil {
		return nil, err
	}
	return &Result{Data: data, Mime: kind, Ext: extensionOf(kind)}, nil
}

// squareOf puts a picture in the middle of a square.
//
// The rules are the ones of the resize of the processBadge of the
// FileServerProxyHandler of the upstream backend: the picture keeps its shape,
// it is made to fit inside the square, and it is made bigger when it is
// smaller than the square.
func squareOf(picture image.Image) *image.NRGBA {
	square := image.NewNRGBA(image.Rect(0, 0, badgeSize, badgeSize))
	scaled := imageproc.Resize(picture, badgeSize, badgeSize, true)

	offsetX := (badgeSize - scaled.Bounds().Dx()) / 2
	offsetY := (badgeSize - scaled.Bounds().Dy()) / 2

	for y := range scaled.Bounds().Dy() {
		for x := range scaled.Bounds().Dx() {
			square.SetNRGBA(offsetX+x, offsetY+y, scaled.NRGBAAt(x, y))
		}
	}

	return square
}

// shadesOf turns the colours of a picture into shades of grey.
//
// The rules are the ones of the greyscale of the library of the images of the
// upstream backend, which weighs the red, the green and the blue of a place
// the way the eye does.
func shadesOf(picture *image.NRGBA) []uint8 {
	shades := make([]uint8, badgeSize*badgeSize)

	for y := range badgeSize {
		for x := range badgeSize {
			colour := picture.NRGBAAt(x, y)
			shades[y*badgeSize+x] = uint8(math.Round(0.2126*float64(colour.R) +
				0.7152*float64(colour.G) +
				0.0722*float64(colour.B)))
		}
	}

	return shades
}

// spread spreads the shades of a picture over the whole range of the shades.
//
// The rules are the ones of the normalise of the library of the images of the
// upstream backend, which stretches the shades of a picture over the whole
// range of them.
func spread(shades []uint8) []uint8 {
	low, high := uint8(255), uint8(0)
	for _, shade := range shades {
		if shade < low {
			low = shade
		}
		if shade > high {
			high = shade
		}
	}

	if high == low {
		return shades
	}

	out := make([]uint8, len(shades))
	for i, shade := range shades {
		out[i] = uint8(math.Round(float64(shade-low) * 255 / float64(high-low)))
	}

	return out
}

// entropy tells the variety of the shades of a picture.
//
// The rules are the ones of the entropy of the statistics of the library of the
// images of the upstream backend, which weighs how much of every shade of a
// picture there is.
func entropy(shades []uint8) float64 {
	var histogram [256]int
	for _, shade := range shades {
		histogram[shade]++
	}

	total := float64(len(shades))
	value := 0.0

	for _, count := range histogram {
		if count == 0 {
			continue
		}
		share := float64(count) / total
		value -= share * math.Log2(share)
	}

	return value
}

// clamp keeps a shade inside the range of the shades.
func clamp(value float64) uint8 {
	if value < 0 {
		return 0
	}
	if value > 255 {
		return 255
	}
	return uint8(math.Round(value))
}
