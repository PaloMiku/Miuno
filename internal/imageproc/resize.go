/*
 * SPDX-FileCopyrightText: Miuno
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

	scaled := image.NewNRGBA(image.Rect(0, 0, scaledWidth, scaledHeight))
	xFilters := axisFilters(scaledWidth, sourceWidth)
	yFilters := axisFilters(scaledHeight, sourceHeight)
	type activeRow struct {
		pixels []float64
	}
	rows := make([]activeRow, scaledHeight)
	activeRows := make([]int, 0, scaledHeight)
	horizontal := make([]float64, scaledWidth*4)
	nextRow := 0
	for sourceY := 0; sourceY < sourceHeight; sourceY++ {
		for nextRow < scaledHeight && yFilters[nextRow].first <= sourceY {
			activeRows = append(activeRows, nextRow)
			nextRow++
		}

		for x, filter := range xFilters {
			red, green, blue, alpha := 0.0, 0.0, 0.0, 0.0
			for sourceX := filter.first; sourceX <= filter.last; sourceX++ {
				weight := axisWeight(sourceX, filter)
				r, g, b, a := read(picture, sourceX, sourceY)
				red += r * weight
				green += g * weight
				blue += b * weight
				alpha += a * weight
			}
			at := x * 4
			horizontal[at], horizontal[at+1], horizontal[at+2], horizontal[at+3] = red, green, blue, alpha
		}

		for active := 0; active < len(activeRows); {
			y := activeRows[active]
			filter := yFilters[y]
			if sourceY > filter.last {
				activeRows = append(activeRows[:active], activeRows[active+1:]...)
				continue
			}
			weight := axisWeight(sourceY, filter)
			row := rows[y].pixels
			if row == nil {
				row = make([]float64, scaledWidth*4)
				rows[y].pixels = row
			}
			for at, value := range horizontal {
				row[at] += value * weight
			}
			if sourceY == filter.last {
				for x := 0; x < scaledWidth; x++ {
					at := x * 4
					scaled.SetNRGBA(x, y, colour(row[at], row[at+1], row[at+2], row[at+3]))
				}
				rows[y].pixels = nil
				activeRows = append(activeRows[:active], activeRows[active+1:]...)
				continue
			}
			active++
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

type axisFilter struct {
	first   int
	last    int
	total   float64
	centre  float64
	stretch float64
}

// axisFilters describes each output coordinate without retaining every
// source weight. Its memory use follows the output size, even for very tall or
// wide source images.
func axisFilters(size, sourceSize int) []axisFilter {
	filters := make([]axisFilter, size)
	scale := float64(size) / float64(sourceSize)
	stretch := 1.0
	if scale < 1 {
		stretch = 1 / scale
	}
	support := float64(lobes) * stretch
	for target := 0; target < size; target++ {
		centre := (float64(target)+0.5)/scale - 0.5
		first := int(math.Ceil(centre - support))
		last := int(math.Floor(centre + support))
		if first < 0 {
			first = 0
		}
		if last > sourceSize-1 {
			last = sourceSize - 1
		}
		if first > last {
			first = last
		}
		total := 0.0
		for source := first; source <= last; source++ {
			total += lanczos3((float64(source) - centre) / stretch)
		}
		if total == 0 || first > last {
			first, last, total = 0, 0, 1
		}
		filters[target] = axisFilter{first: first, last: last, total: total, centre: centre, stretch: stretch}
	}
	return filters
}

func axisWeight(source int, filter axisFilter) float64 {
	return lanczos3((float64(source)-filter.centre)/filter.stretch) / filter.total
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
