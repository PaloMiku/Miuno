/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package identicon draws the icon of an account that has no picture of its
// own.
//
// The upstream backend draws the icon with the library of Node and serves it
// at the path of the identicon. The port draws it with the standard library
// of Go and with the same generator of the numbers, so that the icon of an
// account is the icon that the upstream backend draws.
package identicon

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"
)

// The measures of the picture of the icon.
//
// The rules are the ones of the upstream gen-identicon.ts.
const (
	// size is the height and the width of the picture.
	size = 128
	// resolution is the number of the cells on a side.
	resolution = 5
	// margin is the space around the cells of the picture.
	margin = size / 4
	// halfResolution is the number of the cells on a side of the middle of
	// the picture.
	halfResolution = resolution / 2
)

// The pairs of the colours of the backgrounds of the icons.
//
// The rules are the ones of the upstream gen-identicon.ts.
var colours = [][2]string{
	{"#FF512F", "#DD2476"},
	{"#FF61D2", "#FE9090"},
	{"#72FFB6", "#10D164"},
	{"#FD8451", "#FFBD6F"},
	{"#305170", "#6DFC6B"},
	{"#00C0FF", "#4218B8"},
	{"#009245", "#FCEE21"},
	{"#0100EC", "#FB36F4"},
	{"#FDABDD", "#374A5A"},
	{"#38A2D7", "#561139"},
	{"#121C84", "#8278DA"},
	{"#5761B2", "#1FC5A8"},
	{"#FFDB01", "#0E197D"},
	{"#FF3E9D", "#0E1F40"},
	{"#766eff", "#00d4ff"},
	{"#9bff6e", "#00d4ff"},
	{"#ff6e94", "#00d4ff"},
	{"#ffa96e", "#00d4ff"},
	{"#ffa96e", "#ff009d"},
	{"#ffdd6e", "#ff009d"},
}

// Generate returns the picture of the icon of the given seed.
//
// The rules are the ones of the upstream gen-identicon.ts: the seed chooses the
// pair of the colours of the background and the cells of the white of the
// picture, and the picture is a square of a hundred and twenty eight pixels
// with a margin of a quarter of it.
func Generate(seed string) ([]byte, error) {
	g := newGenerator(seed)

	palette := int(g.number(float64(len(colours))))

	side := [halfResolution][resolution]bool{}
	for x := range side {
		for y := range resolution {
			side[x][y] = g.number(3) == 0
		}
	}

	centre := [resolution]bool{}
	for i := range centre {
		centre[i] = g.number(3) == 0
	}

	return draw(palette, side, centre)
}

// draw returns the picture of the icon.
//
// The rules are the ones of the upstream gen-identicon.ts: the background is a
// gradient that goes from the first colour of the pair to the second one along
// the diagonal of the picture, and the cells of the white lie on the grid of
// the middle of it.
func draw(palette int, side [halfResolution][resolution]bool, centre [resolution]bool) ([]byte, error) {
	if palette < 0 || palette >= len(colours) {
		return nil, fmt.Errorf("identicon: the palette %d is not known", palette)
	}

	from, err := colourOf(colours[palette][0])
	if err != nil {
		return nil, err
	}

	to, err := colourOf(colours[palette][1])
	if err != nil {
		return nil, err
	}

	picture := image.NewNRGBA(image.Rect(0, 0, size, size))

	for y := range size {
		for x := range size {
			at := float64(x+y+1) / float64(2*size)
			picture.SetNRGBA(x, y, color.NRGBA{
				R: blend(from.R, to.R, at),
				G: blend(from.G, to.G, at),
				B: blend(from.B, to.B, at),
				A: 0xff,
			})
		}
	}

	cell := float64(size-margin*2) / resolution

	for x := range resolution {
		for y := range resolution {
			if !isWhite(x, y, side, centre) {
				continue
			}
			paint(picture, x, y, cell)
		}
	}

	var buffer bytes.Buffer
	if err := png.Encode(&buffer, picture); err != nil {
		return nil, fmt.Errorf("identicon: write the picture: %w", err)
	}

	return buffer.Bytes(), nil
}

// isWhite reports whether the cell is white.
//
// The rules are the ones of the upstream gen-identicon.ts: the cells of the
// left of the middle of the picture are the ones of the side, the cells of the
// right of it are the same ones the other way round, and the cells of the
// middle of it are the ones of the centre.
func isWhite(x, y int, side [halfResolution][resolution]bool, centre [resolution]bool) bool {
	middle := (resolution - 1) / 2

	switch {
	case x == middle:
		return centre[y]
	case x < middle:
		return side[x][y]
	default:
		return side[halfResolution-(x-middle)][y]
	}
}

// paint paints the cell of the picture with the white.
//
// The rules are the ones of the upstream gen-identicon.ts, which paints the
// cell with the white. The port paints the places that the cell covers in
// part with the white in that part, the way the drawing of the upstream
// backend paints them.
func paint(picture *image.NRGBA, x, y int, cell float64) {
	left := float64(margin) + cell*float64(x)
	top := float64(margin) + cell*float64(y)

	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}

	for column := range size {
		cover := coverage(float64(column), left, cell)
		if cover == 0 {
			continue
		}
		for row := range size {
			over := coverage(float64(row), top, cell)
			if over == 0 {
				continue
			}
			picture.SetNRGBA(column, row, mixOver(placeColour(picture, column, row), white, cover*over))
		}
	}
}

// coverage returns the part of the place of the picture that the cell covers.
//
// The rules are the ones of the drawing of the upstream backend, which paints
// the place of the picture in the part of it that the cell covers.
func coverage(place, start, cell float64) float64 {
	from := math.Max(place, start)
	to := math.Min(place+1, start+cell)
	if to <= from {
		return 0
	}

	return to - from
}

// mixOver returns the colour that lies under the other one, in the given part.
//
// The rules are the ones of the drawing of the upstream backend, which paints
// the white of the cell over the background of the picture.
func mixOver(bottom, top color.NRGBA, amount float64) color.NRGBA {
	return color.NRGBA{
		R: blend(bottom.R, top.R, amount),
		G: blend(bottom.G, top.G, amount),
		B: blend(bottom.B, top.B, amount),
		A: 0xff,
	}
}

// placeColour returns the colour of the place of the picture.
func placeColour(picture *image.NRGBA, x, y int) color.NRGBA {
	return picture.NRGBAAt(x, y)
}

// blend returns the colour that lies between the two, at the given place.
//
// The rules are the ones of the drawing of the upstream backend, which mixes
// the two colours of the background.
func blend(from, to uint8, at float64) uint8 {
	value := float64(from) + at*(float64(to)-float64(from))

	return uint8(math.Floor(value + 0.5))
}

// colourOf returns the colour of the text of it.
//
// The rules are the ones of the upstream gen-identicon.ts, which names the
// colours of the backgrounds with the text of a colour of the HTML.
func colourOf(text string) (color.NRGBA, error) {
	text = strings.TrimPrefix(text, "#")

	value, err := strconv.ParseUint(text, 16, 32)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("identicon: the colour %q is not known: %w", text, err)
	}

	return color.NRGBA{
		R: uint8(value >> 16),
		G: uint8(value >> 8),
		B: uint8(value),
		A: 0xff,
	}, nil
}
