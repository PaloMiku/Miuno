/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package imageproc

import (
	"image"
	"image/color"
	"testing"
)

func TestResizeMatchesTwoPassReference(t *testing.T) {
	tests := []struct {
		name    string
		bounds  image.Rectangle
		width   int
		height  int
		enlarge bool
	}{
		{name: "downscale", bounds: image.Rect(0, 0, 37, 29), width: 11, height: 13},
		{name: "upscale", bounds: image.Rect(-4, 7, 8, 14), width: 27, height: 24, enlarge: true},
		{name: "narrow", bounds: image.Rect(0, 0, 1, 31), width: 9, height: 7},
		{name: "transparent", bounds: image.Rect(0, 0, 23, 17), width: 8, height: 8},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			picture := image.NewNRGBA(test.bounds)
			for y := test.bounds.Min.Y; y < test.bounds.Max.Y; y++ {
				for x := test.bounds.Min.X; x < test.bounds.Max.X; x++ {
					picture.SetNRGBA(x, y, color.NRGBA{
						R: uint8((x*17 + y*11) & 255),
						G: uint8((x*3 + y*29) & 255),
						B: uint8((x*31 + y*7) & 255),
						A: uint8((x*13 + y*19 + 255) & 255),
					})
				}
			}

			got := Resize(picture, test.width, test.height, test.enlarge)
			want := referenceResize(picture, test.width, test.height, test.enlarge)
			if got.Bounds() != want.Bounds() {
				t.Fatalf("bounds = %v, want %v", got.Bounds(), want.Bounds())
			}
			for y := 0; y < got.Bounds().Dy(); y++ {
				for x := 0; x < got.Bounds().Dx(); x++ {
					if got.NRGBAAt(x, y) != want.NRGBAAt(x, y) {
						t.Fatalf("pixel (%d, %d) = %v, want %v", x, y, got.NRGBAAt(x, y), want.NRGBAAt(x, y))
					}
				}
			}
		})
	}
}

func TestResizeHandlesVeryTallImage(t *testing.T) {
	picture := tallSolidImage{bounds: image.Rect(0, 0, 1, 1_000_000), value: color.NRGBA{R: 48, G: 96, B: 144, A: 255}}
	got := Resize(picture, 498, 422, false)
	if got.Bounds() != image.Rect(0, 0, 1, 422) {
		t.Fatalf("bounds = %v, want (0,0)-(1,422)", got.Bounds())
	}
	for y := 0; y < got.Bounds().Dy(); y++ {
		if pixel := got.NRGBAAt(0, y); pixel != picture.value {
			t.Fatalf("pixel (0, %d) = %v, want %v", y, pixel, picture.value)
		}
	}
}

func referenceResize(picture image.Image, width, height int, enlarge bool) *image.NRGBA {
	bounds := picture.Bounds()
	sourceWidth := bounds.Dx()
	sourceHeight := bounds.Dy()
	scaledWidth, scaledHeight := fit(sourceWidth, sourceHeight, width, height, enlarge)

	rows := make([]float64, scaledWidth*sourceHeight*4)
	for y := 0; y < sourceHeight; y++ {
		for x, weights := range rowWeights(scaledWidth, sourceWidth) {
			red, green, blue, alpha := 0.0, 0.0, 0.0, 0.0
			for _, weight := range weights {
				r, g, b, a := read(picture, weight.at, y)
				red += r * weight.value
				green += g * weight.value
				blue += b * weight.value
				alpha += a * weight.value
			}
			at := (x*sourceHeight + y) * 4
			rows[at], rows[at+1], rows[at+2], rows[at+3] = red, green, blue, alpha
		}
	}

	scaled := image.NewNRGBA(image.Rect(0, 0, scaledWidth, scaledHeight))
	for y, weights := range rowWeights(scaledHeight, sourceHeight) {
		for x := 0; x < scaledWidth; x++ {
			red, green, blue, alpha := 0.0, 0.0, 0.0, 0.0
			for _, weight := range weights {
				at := (x*sourceHeight + weight.at) * 4
				red += rows[at] * weight.value
				green += rows[at+1] * weight.value
				blue += rows[at+2] * weight.value
				alpha += rows[at+3] * weight.value
			}
			scaled.SetNRGBA(x, y, colour(red, green, blue, alpha))
		}
	}
	return scaled
}

type tallSolidImage struct {
	bounds image.Rectangle
	value  color.NRGBA
}

func (picture tallSolidImage) ColorModel() color.Model { return color.NRGBAModel }
func (picture tallSolidImage) Bounds() image.Rectangle { return picture.bounds }
func (picture tallSolidImage) At(_, _ int) color.Color { return picture.value }
