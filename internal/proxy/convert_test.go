/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package proxy

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"testing"
)

// animatedGIF returns a GIF of the two frames of the same size.
func animatedGIF(t *testing.T) []byte {
	t.Helper()

	palette := color.Palette{color.Black, color.White}
	frame := func(fill color.Color) *image.Paletted {
		picture := image.NewPaletted(image.Rect(0, 0, 8, 8), palette)
		for x := 0; x < 8; x++ {
			for y := 0; y < 8; y++ {
				picture.Set(x, y, fill)
			}
		}
		return picture
	}

	var buffer bytes.Buffer
	err := gif.EncodeAll(&buffer, &gif.GIF{
		Image: []*image.Paletted{frame(color.Black), frame(color.White)},
		Delay: []int{10, 10},
	})
	if err != nil {
		t.Fatalf("encode the animated GIF: %v", err)
	}
	return buffer.Bytes()
}

// stillPNG returns a PNG of one picture.
func stillPNG(t *testing.T) []byte {
	t.Helper()

	picture := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	for x := 0; x < 256; x++ {
		for y := 0; y < 256; y++ {
			picture.Set(x, y, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
		}
	}

	var buffer bytes.Buffer
	if err := png.Encode(&buffer, picture); err != nil {
		t.Fatalf("encode the PNG: %v", err)
	}
	return buffer.Bytes()
}

// TestThePictureOfAnAnimationKeepsItsAnimation checks that the picture of an
// emoji that moves is answered as it is.
//
// The port writes the pictures of the PNG and of the JPEG, so a converted
// picture of an animation is the first frame of it: an emoji that moves would
// answer with a picture that does not move.
func TestThePictureOfAnAnimationKeepsItsAnimation(t *testing.T) {
	data := animatedGIF(t)
	file := &File{Data: data, Mime: "image/gif", Ext: "gif", Name: "miku"}

	result, err := Convert(context.Background(), file, Query{Emoji: true})
	if err != nil {
		t.Fatalf("convert the emoji: %v", err)
	}

	if !result.Raw {
		t.Fatalf("the picture of the animation was converted to %s", result.Mime)
	}
	if result.Mime != "image/gif" {
		t.Fatalf("the picture of the animation is answered as %s, want image/gif", result.Mime)
	}
	if !bytes.Equal(result.Data, data) {
		t.Fatal("the picture of the animation is not the picture of the file")
	}
}

// TestThePictureOfAStillEmojiIsMadeSmaller checks that a picture that does not
// move is still made to fit inside the height of an emoji.
func TestThePictureOfAStillEmojiIsMadeSmaller(t *testing.T) {
	file := &File{Data: stillPNG(t), Mime: "image/png", Ext: "png", Name: "still"}

	result, err := Convert(context.Background(), file, Query{Emoji: true})
	if err != nil {
		t.Fatalf("convert the emoji: %v", err)
	}

	if result.Raw {
		t.Fatal("the picture of the emoji was answered as it is")
	}

	picture, err := png.Decode(bytes.NewReader(result.Data))
	if err != nil {
		t.Fatalf("read the picture of the emoji: %v", err)
	}
	if bounds := picture.Bounds(); bounds.Dy() > emojiHeight {
		t.Fatalf("the picture of the emoji is %d pixels high, want at most %d", bounds.Dy(), emojiHeight)
	}
}

// TestThePictureOfAnAnimationAskedToBeStillDoesNotMove checks that the caller
// that asks for a picture that does not move is answered with one.
func TestThePictureOfAnAnimationAskedToBeStillDoesNotMove(t *testing.T) {
	file := &File{Data: animatedGIF(t), Mime: "image/gif", Ext: "gif", Name: "miku"}

	result, err := Convert(context.Background(), file, Query{Emoji: true, Static: true})
	if err != nil {
		t.Fatalf("convert the emoji: %v", err)
	}

	if result.Raw || result.Mime == "image/gif" {
		t.Fatalf("the picture asked to be still is answered as %s", result.Mime)
	}
}
