/*
SPDX-FileCopyrightText: misskey-go contributors
SPDX-License-Identifier: AGPL-3.0-only
*/

package filetype

import (
	"io"
)

// The number of the pieces of the picture of the PNG that the port looks at.
const maximumPngChunkCount = 512

// detectPng tells the kind of the contents of a file of the picture of the
// PNG, which may be a picture that moves.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend: the picture of the PNG begins with the piece that holds
// the head of it, and the picture that moves holds the piece that holds the
// number of the frames before the piece that holds the picture itself.
//
// The library reads the pieces of the picture out of the file itself and
// skips the contents of them, so the contents of a piece never have to fit in
// the bytes that were read at the beginning of the file. Only the head of a
// piece has to be readable, and a picture whose piece of the picture itself
// lies past the end of the file is still a picture of the PNG: the library
// answers with the kind of the PNG for a picture it has read the head of.
//
// A picture that names no picture content is no picture of the PNG, and a
// piece that runs past the end of the file ends the walk.
func (d *detector) detectPng() (Kind, bool) {
	position := int64(8)
	hasSeenImageHeader := false
	hasSeenPicture := false
	moves := false

	for range maximumPngChunkCount {
		if position+8 > d.size {
			break
		}

		length, piece, ok := d.pngChunkHeadAt(position)
		if !ok {
			break
		}

		if piece == "IHDR" {
			// The picture of the PNG begins with a piece of thirteen bytes.
			if length != 13 {
				return kind("", ""), false
			}
			hasSeenImageHeader = true
		}

		switch piece {
		case "IDAT":
			hasSeenPicture = true
		case "acTL":
			moves = true
		case "IEND":
			// The picture ends here, and the bytes after it are not the
			// picture.
			if !hasSeenPicture {
				return kind("", ""), false
			}
			if moves {
				return kind("image/apng", "apng"), true
			}
			return kind("image/png", "png"), true
		}

		if !hasSeenImageHeader && piece != "CgBI" {
			return kind("", ""), false
		}

		position += 8 + int64(length) + 4
	}

	// The walk ended before the picture did, for the file holds no more
	// pieces or holds pieces the port cannot read. The library of the kinds
	// of the files answers with the kind of the PNG for a picture whose head
	// was read, and it names no picture at all for the bytes that hold no
	// picture.
	if !hasSeenPicture {
		return kind("", ""), false
	}
	if moves {
		return kind("image/apng", "apng"), true
	}
	return kind("image/png", "png"), true
}

// pngChunkHeadAt reads the head of a piece of the picture of the PNG at the
// offset: the number of the bytes of its contents and the name of its kind.
//
// The head of a piece lies in the bytes that were read at the beginning of the
// file as long as it lies there, and the file itself is read when it does not.
// The contents of the piece are never read: the walk skips them.
func (d *detector) pngChunkHeadAt(offset int64) (int64, string, bool) {
	var head [8]byte

	if offset+8 <= int64(len(d.head)) {
		copy(head[:], d.head[offset:offset+8])
	} else {
		if d.archive == nil {
			return 0, "", false
		}
		read, err := d.archive.ReadAt(head[:], offset)
		if err != nil && err != io.EOF {
			return 0, "", false
		}
		if read < 8 {
			return 0, "", false
		}
	}

	length := uint64(head[0])<<24 | uint64(head[1])<<16 | uint64(head[2])<<8 | uint64(head[3])

	return int64(length), string(head[4:8]), true
}
