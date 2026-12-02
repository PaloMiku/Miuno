/*
SPDX-FileCopyrightText: misskey-go contributors
SPDX-License-Identifier: AGPL-3.0-only
*/

package filetype

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"testing"
)

// pngPiece makes a piece of the picture of the PNG out of its kind and its
// contents.
func pngPiece(kind string, contents []byte) []byte {
	piece := make([]byte, 0, 12+len(contents))
	length := make([]byte, 4)
	binary.BigEndian.PutUint32(length, uint32(len(contents)))
	piece = append(piece, length...)
	piece = append(piece, kind...)
	piece = append(piece, contents...)
	checksum := make([]byte, 4)
	binary.BigEndian.PutUint32(checksum, crc32.ChecksumIEEE(piece[4:]))
	return append(piece, checksum...)
}

// pngOf makes a picture of the PNG out of the pieces that are given after the
// piece of the head of it.
func pngOf(pieces ...[]byte) []byte {
	picture := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}
	picture = append(picture, pngPiece("IHDR", make([]byte, 13))...)
	for _, piece := range pieces {
		picture = append(picture, piece...)
	}
	return append(picture, pngPiece("IEND", nil)...)
}

// detectOf tells the kind of the contents of a file with the head that is
// given.
func detectOf(t *testing.T, data []byte, head int) (Kind, bool) {
	t.Helper()
	begin := data
	if len(begin) > head {
		begin = begin[:head]
	}
	return Detect(begin, bytes.NewReader(data), int64(len(data)))
}

// TestThePictureOfThePngIsToldWithALargePiece holds that a picture of the
// PNG whose piece of the picture itself is larger than the bytes that were
// read is still a picture of the PNG.
//
// The library of the kinds of the files of the upstream backend reads the head
// of a piece and skips its contents, so the contents of a piece never have to
// fit in the bytes that were read.
func TestThePictureOfThePngIsToldWithALargePiece(t *testing.T) {
	picture := pngOf(pngPiece("IDAT", make([]byte, 65536)))

	for _, head := range []int{4101, 64 * 1024} {
		kind, ok := detectOf(t, picture, head)
		if !ok || kind.Mime != "image/png" {
			t.Fatalf("the picture with a head of %d bytes is %q (%v), want a picture of the PNG", head, kind.Mime, ok)
		}
	}
}

// TestThePictureOfThePngIsToldWithTheSmallPiecesBeforeIt holds that a
// picture of the PNG that holds the small pieces before the piece of the
// picture itself is told the same way.
func TestThePictureOfThePngIsToldWithTheSmallPiecesBeforeIt(t *testing.T) {
	picture := pngOf(
		pngPiece("cHRM", make([]byte, 32)),
		pngPiece("tEXt", []byte("Comment\000hello")),
		pngPiece("IDAT", make([]byte, 27330)),
	)

	for _, head := range []int{4101, 64 * 1024} {
		kind, ok := detectOf(t, picture, head)
		if !ok || kind.Mime != "image/png" {
			t.Fatalf("the picture with a head of %d bytes is %q (%v), want a picture of the PNG", head, kind.Mime, ok)
		}
	}
}

// TestThePictureThatMovesIsTold holds that a picture of the PNG that holds
// the piece of the number of the frames before the piece of the picture
// itself is a picture that moves.
func TestThePictureThatMovesIsTold(t *testing.T) {
	picture := pngOf(
		pngPiece("acTL", make([]byte, 8)),
		pngPiece("IDAT", make([]byte, 4096)),
	)

	kind, ok := detectOf(t, picture, 4101)
	if !ok || kind.Mime != "image/apng" {
		t.Fatalf("the picture that moves is %q (%v), want a picture that moves", kind.Mime, ok)
	}
}

// TestTheBytesThatHoldNoPictureAreNoPicture holds that the bytes that name
// no picture of the PNG name no picture at all.
func TestTheBytesThatHoldNoPictureAreNoPicture(t *testing.T) {
	picture := pngOf()

	kind, ok := detectOf(t, picture, 4101)
	if ok {
		t.Fatalf("the bytes that hold no picture are %q, want no picture", kind.Mime)
	}
}
