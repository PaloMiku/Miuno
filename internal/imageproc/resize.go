/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package imageproc

import (
	"image"
	"image/color"
	"math"
)

// The number of the lobes of the kernel of the scaling.
//
// The rules are the ones of the library of the images of the upstream backend,
// which scales the pictures with the kernel of the three lobes.
const lobes = 3

// Resize scales a picture so that it fits inside a size.
//
// The rules are the ones of the library of the images of the upstream backend:
// the picture keeps its shape, the kernel of the three lobes weighs the places
// of it, and the colours are weighed with the transparency they hold, for the
// edges of the picture to keep their colours.
//
// A picture that is smaller than the size is not made bigger, unless the
// caller asks for it.
func Resize(picture image.Image, width, height int, enlarge bool) *image.NRGBA {
	bounds := picture.Bounds()
	sourceWidth := bounds.Dx()
	sourceHeight := bounds.Dy()

	scaledWidth, scaledHeight := fit(sourceWidth, sourceHeight, width, height, enlarge)

	// The picture is scaled in two steps, the rows first and then the columns,
	// for the work to stay small.
	rows := scaleRows(picture, scaledWidth, sourceWidth, sourceHeight)

	scaled := image.NewNRGBA(image.Rect(0, 0, scaledWidth, scaledHeight))
	weights := rowWeights(scaledHeight, sourceHeight)
	for y := 0; y < scaledHeight; y++ {
		for x := 0; x < scaledWidth; x++ {
			red, green, blue, alpha := 0.0, 0.0, 0.0, 0.0
			for _, w := range weights[y] {
				at := (x*sourceHeight + w.at) * 4
				red += rows[at] * w.value
				green += rows[at+1] * w.value
				blue += rows[at+2] * w.value
				alpha += rows[at+3] * w.value
			}
			scaled.SetNRGBA(x, y, colour(red, green, blue, alpha))
		}
	}

	return scaled
}

// fit scales a size so that it fits inside a box.
//
// The rules are the ones of the library of the images of the upstream backend:
// the picture keeps its shape, and it is made bigger when it is smaller than
// the box and the caller asks for it.
//
// A side of the box of zero means that the picture is made to fit inside the
// other side alone, the way the library of the upstream backend makes it when
// only one of them is named.
func fit(width, height, boxWidth, boxHeight int, enlarge bool) (int, int) {
	var scale float64

	switch {
	case boxWidth <= 0 && boxHeight <= 0:
		scale = 1
	case boxWidth <= 0:
		scale = float64(boxHeight) / float64(height)
	case boxHeight <= 0:
		scale = float64(boxWidth) / float64(width)
	default:
		scale = math.Min(float64(boxWidth)/float64(width), float64(boxHeight)/float64(height))
	}

	if scale > 1 && !enlarge {
		scale = 1
	}
	scaledWidth := int(math.Round(float64(width) * scale))
	scaledHeight := int(math.Round(float64(height) * scale))
	if scaledWidth < 1 {
		scaledWidth = 1
	}
	if scaledHeight < 1 {
		scaledHeight = 1
	}
	return scaledWidth, scaledHeight
}

// scaleRows scales the columns of a picture and holds the colours of the
// result.
//
// The colours are held as the light of the screen with the transparency they
// hold, for the edges of the picture to keep their colours.
func scaleRows(picture image.Image, width, sourceWidth, sourceHeight int) []float64 {
	rows := make([]float64, width*sourceHeight*4)
	weights := rowWeights(width, sourceWidth)
	for y := 0; y < sourceHeight; y++ {
		for x := range weights {
			red, green, blue, alpha := 0.0, 0.0, 0.0, 0.0
			for _, w := range weights[x] {
				r, g, b, a := read(picture, w.at, y)
				red += r * w.value
				green += g * w.value
				blue += b * w.value
				alpha += a * w.value
			}
			at := (x*sourceHeight + y) * 4
			rows[at] = red
			rows[at+1] = green
			rows[at+2] = blue
			rows[at+3] = alpha
		}
	}
	return rows
}

// A weight weighs a place of the source.
//
// The rules are the ones of the library of the images of the upstream backend:
// every place of the result holds a few places of the source, and the weights
// of them are made to add up to one.
type weight struct {
	// at is the place of the source.
	at int
	// value is how much of it belongs to the place of the result.
	value float64
}

// rowWeights weighs the places of the source that every place of the result
// holds.
//
// The rules are the ones of the library of the images of the upstream backend:
// the kernel of the three lobes is stretched when the picture is made smaller,
// and the weights are made to add up to one.
func rowWeights(width, sourceWidth int) [][]weight {
	weights := make([][]weight, width)

	// The number of the places of the result that every place of the source
	// holds.
	scale := float64(width) / float64(sourceWidth)

	// The kernel of the three lobes is stretched when the picture is made
	// smaller, for the places of the source to be weighed the way the eye
	// weighs them.
	stretch := 1.0
	if scale < 1 {
		stretch = 1 / scale
	}
	support := float64(lobes) * stretch

	for x := 0; x < width; x++ {
		// The place of the source that the place of the result lies on.
		centre := (float64(x)+0.5)/scale - 0.5

		first := int(math.Ceil(centre - support))
		last := int(math.Floor(centre + support))
		if first < 0 {
			first = 0
		}
		if last > sourceWidth-1 {
			last = sourceWidth - 1
		}
		if first > last {
			first = last
		}

		places := make([]weight, 0, last-first+1)
		total := 0.0
		for i := first; i <= last; i++ {
			value := lanczos3((float64(i) - centre) / stretch)
			places = append(places, weight{at: i, value: value})
			total += value
		}
		if total == 0 || len(places) == 0 {
			places = []weight{{at: 0, value: 1}}
			total = 1
		}
		for i := range places {
			places[i].value /= total
		}
		weights[x] = places
	}
	return weights
}

// lanczos3 weighs a place of a picture.
//
// The rules are the ones of the library of the images of the upstream backend:
// the kernel of the three lobes holds the place itself and the ones around it.
func lanczos3(distance float64) float64 {
	if distance < 0 {
		distance = -distance
	}
	if distance >= float64(lobes) {
		return 0
	}
	if distance == 0 {
		return 1
	}
	pi := math.Pi
	return math.Sin(pi*distance) / (pi * distance) * math.Sin(pi*distance/float64(lobes)) / (pi * distance / float64(lobes))
}

// read reads the colour of a place of a picture.
//
// The colour is the light of the screen with the transparency it holds.
func read(picture image.Image, x, y int) (float64, float64, float64, float64) {
	bounds := picture.Bounds()
	x += bounds.Min.X
	y += bounds.Min.Y

	switch source := picture.(type) {
	case *image.NRGBA:
		at := source.PixOffset(x, y)
		alpha := float64(source.Pix[at+3])
		scale := alpha / 255
		return float64(source.Pix[at]) * scale, float64(source.Pix[at+1]) * scale, float64(source.Pix[at+2]) * scale, alpha
	case *image.RGBA:
		at := source.PixOffset(x, y)
		return float64(source.Pix[at]), float64(source.Pix[at+1]), float64(source.Pix[at+2]), float64(source.Pix[at+3])
	}
	colour := color.NRGBAModel.Convert(picture.At(x, y)).(color.NRGBA)
	alpha := float64(colour.A)
	scale := alpha / 255
	return float64(colour.R) * scale, float64(colour.G) * scale, float64(colour.B) * scale, alpha
}

// colour turns the weighed light of a place into a colour of the screen.
//
// The rules are the ones of the library of the images of the upstream backend:
// the light is divided by the transparency it holds, for the edges of the
// picture to keep their colours.
func colour(red, green, blue, alpha float64) color.NRGBA {
	if alpha <= 0 {
		return color.NRGBA{}
	}
	scale := 255 / alpha
	return color.NRGBA{
		R: uint8(math.Round(math.Min(255, math.Max(0, red*scale)))),
		G: uint8(math.Round(math.Min(255, math.Max(0, green*scale)))),
		B: uint8(math.Round(math.Min(255, math.Max(0, blue*scale)))),
		A: uint8(math.Round(math.Min(255, math.Max(0, alpha)))),
	}
}
