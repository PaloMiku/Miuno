/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package sensitivedetect

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"

	"github.com/PaloMiku/miuno/internal/imageproc"
)

// The size of the pictures that the service is asked about.
//
// The rules are the ones of the upstream FileInfoService, which sends the
// pictures of the drive to the service in a square of this size.
const pictureSize = 299

// The colour of the background of the pictures that the service is asked about.
//
// The rules are the ones of the upstream FileInfoService, which fills the
// places of the transparency of the picture with a grey of this colour.
var background = color.NRGBA{R: 119, G: 119, B: 119, A: 255}

// Normalise prepares a picture for the service.
//
// The rules are the ones of the upstream FileInfoService, which turns the
// picture around the way its data of the camera tells, which cuts it to a
// square, which fills the places of its transparency with a grey and which
// writes it down as a picture of the PNG.
//
// It returns the contents of the picture that the service is asked about.
func Normalise(picture image.Image, orientation int) ([]byte, error) {
	if picture == nil {
		return nil, fmt.Errorf("sensitivedetect: the picture is missing")
	}

	turned := turn(picture, orientation)
	square := cover(turned, pictureSize)
	flat := flatten(square, background)

	var buffer bytes.Buffer
	if err := png.Encode(&buffer, flat); err != nil {
		return nil, fmt.Errorf("sensitivedetect: write the picture: %w", err)
	}

	return buffer.Bytes(), nil
}

// turn turns a picture the way the data of the camera of it tells.
//
// The rules are the ones of the upstream FileInfoService, which turns the
// picture the way the library of the images of the upstream backend turns it,
// and the numbers of the pieces of the data of the camera are the ones of the
// EXIF.
func turn(picture image.Image, orientation int) image.Image {
	switch orientation {
	case 2:
		return flipHorizontal(picture)
	case 3:
		return turn180(picture)
	case 4:
		return flipVertical(picture)
	case 5:
		return turnLeft(flipHorizontal(picture))
	case 6:
		return turnRight(picture)
	case 7:
		return turnRight(flipHorizontal(picture))
	case 8:
		return turnLeft(picture)
	}

	return picture
}

// turnRight turns a picture to the right.
func turnRight(picture image.Image) image.Image {
	bounds := picture.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	out := image.NewNRGBA(image.Rect(0, 0, height, width))
	for y := range width {
		for x := range height {
			out.SetNRGBA(x, y, colourOf(picture, bounds.Min.X+y, bounds.Min.Y+height-1-x))
		}
	}

	return out
}

// turnLeft turns a picture to the left.
func turnLeft(picture image.Image) image.Image {
	bounds := picture.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	out := image.NewNRGBA(image.Rect(0, 0, height, width))
	for y := range width {
		for x := range height {
			out.SetNRGBA(x, y, colourOf(picture, bounds.Min.X+width-1-y, bounds.Min.Y+x))
		}
	}

	return out
}

// turn180 turns a picture around.
func turn180(picture image.Image) image.Image {
	bounds := picture.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	out := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			out.SetNRGBA(x, y, colourOf(picture, bounds.Min.X+width-1-x, bounds.Min.Y+height-1-y))
		}
	}

	return out
}

// flipHorizontal turns a picture over from left to right.
func flipHorizontal(picture image.Image) image.Image {
	bounds := picture.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	out := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			out.SetNRGBA(x, y, colourOf(picture, bounds.Min.X+width-1-x, bounds.Min.Y+y))
		}
	}

	return out
}

// flipVertical turns a picture over from top to bottom.
func flipVertical(picture image.Image) image.Image {
	bounds := picture.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	out := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			out.SetNRGBA(x, y, colourOf(picture, bounds.Min.X+x, bounds.Min.Y+height-1-y))
		}
	}

	return out
}

// colourOf returns the colour of a place of a picture.
func colourOf(picture image.Image, x, y int) color.NRGBA {
	red, green, blue, alpha := picture.At(x, y).RGBA()
	if alpha == 0 {
		return color.NRGBA{}
	}

	// The colours of the picture are the light of the screen, and the
	// transparency is held apart of them.
	return color.NRGBA{
		R: uint8(red * 0xffff / alpha),
		G: uint8(green * 0xffff / alpha),
		B: uint8(blue * 0xffff / alpha),
		A: uint8(alpha >> 8),
	}
}

// cover scales a picture so that it fills a square and cuts the rest away.
//
// The rules are the ones of the upstream FileInfoService, which lets the
// library of the images of the upstream backend cut the picture to a square,
// and which makes the picture bigger when it is smaller than the square.
func cover(picture image.Image, size int) *image.NRGBA {
	bounds := picture.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width < 1 || height < 1 {
		return image.NewNRGBA(image.Rect(0, 0, size, size))
	}

	scale := math.Max(float64(size)/float64(width), float64(size)/float64(height))
	scaledWidth := int(math.Round(float64(width) * scale))
	scaledHeight := int(math.Round(float64(height) * scale))
	if scaledWidth < size {
		scaledWidth = size
	}
	if scaledHeight < size {
		scaledHeight = size
	}

	scaled := imageproc.Resize(picture, scaledWidth, scaledHeight, true)

	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	offsetX := (scaledWidth - size) / 2
	offsetY := (scaledHeight - size) / 2

	for y := range size {
		for x := range size {
			out.SetNRGBA(x, y, colourOf(scaled, offsetX+x, offsetY+y))
		}
	}

	return out
}

// flatten fills the places of the transparency of a picture with a colour.
//
// The rules are the ones of the upstream FileInfoService, which fills the
// places of the transparency of the picture with a grey.
func flatten(picture *image.NRGBA, fill color.NRGBA) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, picture.Rect.Dx(), picture.Rect.Dy()))

	for y := range picture.Rect.Dy() {
		for x := range picture.Rect.Dx() {
			colour := picture.NRGBAAt(x, y)
			if colour.A == 0xff {
				out.SetNRGBA(x, y, colour)
				continue
			}

			alpha := float64(colour.A) / 255
			out.SetNRGBA(x, y, color.NRGBA{
				R: uint8(float64(colour.R)*alpha + float64(fill.R)*(1-alpha)),
				G: uint8(float64(colour.G)*alpha + float64(fill.G)*(1-alpha)),
				B: uint8(float64(colour.B)*alpha + float64(fill.B)*(1-alpha)),
				A: 0xff,
			})
		}
	}

	return out
}
