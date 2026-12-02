/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package qr renders a text as a QR code.
//
// The upstream backend uses the library of the QR codes of Node, and the
// frontend shows the picture of the code when an account sets up its second
// factor. This port renders the code itself, so that the backend needs no
// library of Node.
//
// The codes of this package hold their text in the byte mode and use the
// level M of the error correction, the way the upstream library renders them
// by default.
package qr

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
)

// Options configures the rendering of a QR code.
type Options struct {
	// Scale is the number of pixels a module of the code is wide.
	//
	// A value that is not positive means the default of four pixels.
	Scale int
	// Margin is the number of modules of the quiet zone around the code.
	//
	// A value that is not positive means the default of four modules.
	Margin int
	// Dark is the colour of the modules of the code.
	//
	// A nil colour means black.
	Dark color.Color
	// Light is the colour of the background of the code.
	//
	// A nil colour means white.
	Light color.Color
}

// The defaults of the rendering.
//
// The rules are the ones of the upstream library: the modules of the code are
// four pixels wide and the quiet zone around it holds four modules.
const (
	defaultScale  = 4
	defaultMargin = 4
)

// Matrix holds the modules of a QR code.
type Matrix struct {
	// Size is the number of the modules on a side of the code.
	Size int
	// Modules holds the modules of the code, row by row.
	//
	// A module that is true is a dark one.
	Modules [][]bool
}

// Encode renders a text as a QR code.
//
// The code holds the text in the modes that take the fewest bits, and uses the
// level M of the error correction, the way the upstream library renders it by
// default.
func Encode(text string) (*Matrix, error) {
	_, _, m, err := encodeParts(text)
	return m, err
}

// encodeParts renders a text as a QR code and returns the version and the
// mask of the code as well.
func encodeParts(text string) (int, int, *Matrix, error) {
	if text == "" {
		return 0, 0, nil, fmt.Errorf("qr: the code holds no text")
	}

	// The version that holds the pieces of the text gives the number of the
	// bits of the count of the characters, which the choice of the modes
	// depends on.
	estimated := bestVersion(splitSegments(text))
	if estimated == 0 {
		estimated = 40
	}

	segments, err := optimizeSegments(text, estimated)
	if err != nil {
		return 0, 0, nil, err
	}

	version := bestVersion(segments)
	if version == 0 {
		return 0, 0, nil, fmt.Errorf("qr: the text is too long for a code")
	}

	codewords, err := createCodewords(segments, version)
	if err != nil {
		return 0, 0, nil, err
	}

	m, mask, err := createSymbolWithMask(codewords, version)
	if err != nil {
		return 0, 0, nil, err
	}

	return version, mask, m, nil
}

// PNG renders the code as a picture.
//
// The rules are the ones of the upstream library: the modules of the code are
// four pixels wide and the quiet zone around it holds four modules.
func (m *Matrix) PNG(opts Options) ([]byte, error) {
	if m == nil {
		return nil, fmt.Errorf("qr: cannot render a missing code")
	}

	scale := opts.Scale
	if scale <= 0 {
		scale = defaultScale
	}

	margin := opts.Margin
	if margin <= 0 {
		margin = defaultMargin
	}

	dark := opts.Dark
	if dark == nil {
		dark = color.Black
	}

	light := opts.Light
	if light == nil {
		light = color.White
	}

	size := (m.Size + margin*2) * scale
	img := image.NewRGBA(image.Rect(0, 0, size, size))

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.Set(x, y, light)
		}
	}

	for row := 0; row < m.Size; row++ {
		for col := 0; col < m.Size; col++ {
			if !m.Modules[row][col] {
				continue
			}

			for y := 0; y < scale; y++ {
				for x := 0; x < scale; x++ {
					img.Set((col+margin)*scale+x, (row+margin)*scale+y, dark)
				}
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("qr: write the picture: %w", err)
	}

	return buf.Bytes(), nil
}

// DataURL renders the code as the address of a picture.
//
// The rules are the ones of the upstream library: the address holds a picture
// of the code, encoded as base64.
func (m *Matrix) DataURL(opts Options) (string, error) {
	raw, err := m.PNG(opts)
	if err != nil {
		return "", err
	}

	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw), nil
}
