/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package blurhash computes the blurhash of a picture.
//
// The upstream backend computes the hash of the pictures of the drive with the
// library of the blurhash of Node, and the frontend shows the picture the hash
// describes while the picture itself is still loading. This port computes the
// hash itself, so that the backend needs no library of Node.
//
// The rules are the ones of the upstream library: the picture is scaled to fit
// inside a square of sixty four pixels, the colours of the picture are turned
// into the linear light, and the parts of the picture are written down as a
// short text of the base eighty three.
package blurhash

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/PaloMiku/miuno/internal/imageproc"
)

// Size is the side of the square the picture is scaled into.
//
// The rules are the ones of the upstream backend, which scales the picture to
// fit inside a square of sixty four pixels before it counts its parts.
const Size = 64

// errNoPicture is the error of a picture that is not there.
var errNoPicture = fmt.Errorf("blurhash: there is no picture")

// EncodeImage computes the hash of a picture.
//
// The rules are the ones of the upstream backend: the picture is scaled to fit
// inside a square of sixty four pixels, the colours of it are the ones of the
// light, and the parts of it are written down as a short text.
//
// The picture is scaled with the kernel of the three lobes, the way the library
// of the images of the upstream backend scales it. The two scalings do not
// weigh the pictures in the same way, so the hashes of the port and the hashes
// of the upstream backend may differ in their last characters.
func EncodeImage(picture image.Image, partX, partY int) (string, error) {
	if picture == nil {
		return "", errNoPicture
	}

	scaled := imageproc.Resize(picture, Size, Size, true)
	width := scaled.Rect.Dx()
	height := scaled.Rect.Dy()

	pixels := make([]byte, width*height*bytesOfAPix)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			at := scaled.PixOffset(x, y)
			copy(pixels[x*bytesOfAPix+y*width*bytesOfAPix:], scaled.Pix[at:at+bytesOfAPix])
		}
	}

	return Encode(pixels, width, height, partX, partY)
}

// The characters of the base eighty three.
//
// The order of the characters is the one of the upstream library, for the
// hashes of the port and the hashes of the upstream backend to mean the same.
const digits = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz#$%*+,-.:;=?@[]^_{|}~"

// The bounds of the number of the parts of a hash.
//
// The rules are the ones of the upstream library: a hash holds between one and
// nine parts on each of its two axes.
const (
	leastParts  = 1
	mostParts   = 9
	bytesOfAPix = 4
)

// Encode turns the pixels of a picture into the text of its hash.
//
// The pixels hold the colour of every pixel of the picture, four bytes for
// each of them: the red, the green, the blue and the alpha, in the order of the
// rows. The colours are the ones of the light, and the alpha is the one of the
// transparency.
//
// The rules are the ones of the upstream library: the colours are turned into
// the linear light, the parts of the picture are counted, and the parts are
// written down in the base eighty three.
func Encode(pixels []byte, width, height, partX, partY int) (string, error) {
	if partX < leastParts || partX > mostParts || partY < leastParts || partY > mostParts {
		return "", fmt.Errorf("blurhash: a hash holds between %d and %d parts on each of its axes", leastParts, mostParts)
	}
	if width <= 0 || height <= 0 {
		return "", fmt.Errorf("blurhash: the size of the picture must be positive")
	}
	if width > len(pixels) || height > len(pixels) || width*height*bytesOfAPix != len(pixels) {
		return "", fmt.Errorf("blurhash: the size of the picture does not match the pixels")
	}

	parts := make([][3]float64, 0, partX*partY)
	for y := 0; y < partY; y++ {
		for x := 0; x < partX; x++ {
			// The first part holds the average of the picture, and the other
			// parts hold the details of it.
			normalisation := 2.0
			if x == 0 && y == 0 {
				normalisation = 1
			}
			parts = append(parts, count(pixels, width, height, x, y, normalisation))
		}
	}

	direct := parts[0]
	details := parts[1:]

	var hash strings.Builder

	// The first character tells how many parts the hash holds.
	size := partX - 1 + (partY-1)*9
	hash.WriteString(encode83(size, 1))

	// The second character tells how strong the details are.
	maximum := 1.0
	if len(details) > 0 {
		strongest := 0.0
		for _, detail := range details {
			for _, value := range detail {
				if value > strongest {
					strongest = value
				}
			}
		}
		quantised := math.Floor(strongest*166 - 0.5)
		if quantised < 0 {
			quantised = 0
		}
		if quantised > 82 {
			quantised = 82
		}
		maximum = (quantised + 1) / 166
		hash.WriteString(encode83(int(quantised), 1))
	} else {
		hash.WriteString(encode83(0, 1))
	}

	// The next four characters hold the average colour of the picture.
	hash.WriteString(encode83(encodeDirect(direct), 4))

	// The other characters hold the details, two for each of them.
	for _, detail := range details {
		hash.WriteString(encode83(encodeDetail(detail, maximum), 2))
	}

	return hash.String(), nil
}

// count counts the part of the picture at the place of the axis.
//
// The rules are the ones of the upstream library: the colours are turned into
// the linear light, and the part is weighed against the cosine of the place of
// every pixel.
func count(pixels []byte, width, height, partX, partY int, normalisation float64) [3]float64 {
	var red, green, blue float64

	bytesPerRow := width * bytesOfAPix
	for x := 0; x < width; x++ {
		for y := 0; y < height; y++ {
			at := x*bytesOfAPix + y*bytesPerRow
			part := normalisation *
				math.Cos(math.Pi*float64(partX)*float64(x)/float64(width)) *
				math.Cos(math.Pi*float64(partY)*float64(y)/float64(height))
			red += part * toLinear(float64(pixels[at]))
			green += part * toLinear(float64(pixels[at+1]))
			blue += part * toLinear(float64(pixels[at+2]))
		}
	}

	scale := 1 / float64(width*height)
	return [3]float64{red * scale, green * scale, blue * scale}
}

// encodeDirect turns the average colour of a picture into a number.
//
// The rules are the ones of the upstream library: the colour is turned back
// into the light of the screen and the three parts of it are written into one
// number.
func encodeDirect(colour [3]float64) int {
	red := fromLinear(colour[0])
	green := fromLinear(colour[1])
	blue := fromLinear(colour[2])
	return red<<16 + green<<8 + blue
}

// encodeDetail turns the detail of a picture into a number.
//
// The rules are the ones of the upstream library: the detail is weighed
// against the strongest of them, and the three parts of it are written into
// one number.
func encodeDetail(detail [3]float64, maximum float64) int {
	red := quantise(detail[0] / maximum)
	green := quantise(detail[1] / maximum)
	blue := quantise(detail[2] / maximum)
	return red*19*19 + green*19 + blue
}

// quantise weighs a part of a detail against the strongest detail.
//
// The rules are the ones of the upstream library: the part is squared, and the
// result is written down as a number between zero and eighteen.
func quantise(value float64) int {
	quantised := math.Floor(signPower(value, 0.5)*9 + 9.5)
	if quantised < 0 {
		quantised = 0
	}
	if quantised > 18 {
		quantised = 18
	}
	return int(quantised)
}

// signPower raises a number to a power and keeps its sign.
//
// The rules are the ones of the upstream library: the number is raised with its
// sign kept aside, and the sign is put back afterwards.
func signPower(value, power float64) float64 {
	if value < 0 {
		return -math.Pow(-value, power)
	}
	return math.Pow(value, power)
}

// toLinear turns a colour of the screen into the colour of the light.
//
// The rules are the ones of the upstream library: the colour of the screen is
// divided by the brightest of it, and the light is raised to the power of two
// and four tenths.
func toLinear(value float64) float64 {
	v := value / 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

// fromLinear turns the colour of the light into a colour of the screen.
//
// The rules are the ones of the upstream library: the light is held between
// the darkest and the brightest, and the colour of the screen is the light
// raised to the power of one and two fifths.
func fromLinear(value float64) int {
	v := math.Max(0, math.Min(1, value))
	if v <= 0.0031308 {
		return int(math.Trunc(v*12.92*255 + 0.5))
	}
	return int(math.Trunc((1.055*math.Pow(v, 1/2.4)-0.055)*255 + 0.5))
}

// The powers of the base eighty three.
//
// The rules are the ones of the upstream library: the number is divided by the
// power of the base, and the number is never longer than four characters.
var powers = []int{1, 83, 6889, 571787, 47458321}

// encode83 writes a number down in the base eighty three.
//
// The rules are the ones of the upstream library: the number is written with
// as many characters as it is told to have, and the characters that are missing
// at the front are filled with the first of them.
func encode83(number, length int) string {
	var text strings.Builder
	for i := 1; i <= length; i++ {
		digit := (number / powers[length-i]) % 83
		text.WriteByte(digits[digit])
	}
	return text.String()
}

// decode83 reads a number written down in the base eighty three.
func decode83(text string) int {
	number := 0
	for i := 0; i < len(text); i++ {
		number = number*83 + strings.IndexByte(digits, text[i])
	}
	return number
}
