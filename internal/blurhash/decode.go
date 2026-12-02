/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package blurhash

import (
	"fmt"
	"math"
)

// Decode turns the text of a hash back into the pixels of a picture.
//
// The rules are the ones of the upstream library: the hash tells how many
// parts it holds, the first character of it holds the average colour of the
// picture, and the other characters hold the details of it.
//
// The punch makes the details of the picture stronger or weaker. A value that
// is not positive means the one of the upstream library.
func Decode(hash string, width, height int, punch float64) ([]byte, error) {
	if err := validate(hash); err != nil {
		return nil, err
	}
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("blurhash: the size of the picture must be positive")
	}
	if punch <= 0 {
		punch = 1
	}

	size := decode83(hash[0:1])
	partsX := size%9 + 1
	partsY := size/9 + 1

	maximum := (float64(decode83(hash[1:2])) + 1) / 166

	colours := make([][3]float64, 0, partsX*partsY)
	for i := 0; i < partsX*partsY; i++ {
		if i == 0 {
			colours = append(colours, decodeDirect(decode83(hash[2:6])))
			continue
		}
		colours = append(colours, decodeDetail(decode83(hash[4+i*2:6+i*2]), maximum*punch))
	}

	bytesPerRow := width * bytesOfAPix
	pixels := make([]byte, bytesPerRow*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			var red, green, blue float64
			for j := 0; j < partsY; j++ {
				for i := 0; i < partsX; i++ {
					part := math.Cos(math.Pi*float64(x)*float64(i)/float64(width)) *
						math.Cos(math.Pi*float64(y)*float64(j)/float64(height))
					colour := colours[i+j*partsX]
					red += colour[0] * part
					green += colour[1] * part
					blue += colour[2] * part
				}
			}
			at := x*bytesOfAPix + y*bytesPerRow
			pixels[at] = byte(fromLinear(red))
			pixels[at+1] = byte(fromLinear(green))
			pixels[at+2] = byte(fromLinear(blue))
			pixels[at+3] = 255
		}
	}

	return pixels, nil
}

// validate checks that a hash holds what a hash of the upstream library holds.
func validate(hash string) error {
	if len(hash) < 6 {
		return fmt.Errorf("blurhash: the text of a hash holds at least six characters")
	}
	size := decode83(hash[0:1])
	partsX := size%9 + 1
	partsY := size/9 + 1
	if len(hash) != 4+2*partsX*partsY {
		return fmt.Errorf("blurhash: the text of the hash holds %d characters, but it should hold %d", len(hash), 4+2*partsX*partsY)
	}
	return nil
}

// decodeDirect turns the number of the average colour back into a colour.
func decodeDirect(number int) [3]float64 {
	red := number >> 16
	green := (number >> 8) & 255
	blue := number & 255
	return [3]float64{toLinear(float64(red)), toLinear(float64(green)), toLinear(float64(blue))}
}

// decodeDetail turns the number of a detail back into a colour.
func decodeDetail(number int, maximum float64) [3]float64 {
	red := float64(number/(19*19) - 9)
	green := float64((number/19)%19 - 9)
	blue := float64(number%19 - 9)
	return [3]float64{
		signPower(red/9, 2) * maximum,
		signPower(green/9, 2) * maximum,
		signPower(blue/9, 2) * maximum,
	}
}
