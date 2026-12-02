/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package filetype

import (
	"strconv"
	"strings"
)

// The number of the pieces of the head of the picture of the TIFF that the
// port looks at.
const maximumTiffTagCount = 512

// The numbers of the pieces of the head of the picture of the TIFF that tell
// the pictures of the cameras.
const (
	tiffTagSonyArw  = 50341
	tiffTagAdobeDng = 50706
)

// detectTiff tells the kind of the contents of a file of the picture of the
// TIFF, which may be a picture of a camera.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which looks at the number of the version of the head of
// the picture, and then at the pieces of the list of the picture, where the
// cameras of the pictures of the raw hold the name of them.
func (d *detector) detectTiff(bigEndian bool) (Kind, bool) {
	version := d.uintAt(2, 2, bigEndian)
	ifdOffset := d.uintAt(4, 4, bigEndian)

	if version == 43 {
		// The head of the big picture of the TIFF
		return kind("image/tiff", "tif"), true
	}

	if version != 42 {
		return kind("", ""), false
	}

	if ifdOffset >= 6 {
		if d.checkString(8, "CR") {
			return kind("image/x-canon-cr2", "cr2"), true
		}

		if ifdOffset >= 8 {
			first := d.uintAt(8, 2, bigEndian)
			second := d.uintAt(10, 2, bigEndian)

			if (first == 0x1c && second == 0xfe) || (first == 0x1f && second == 0x0b) {
				return kind("image/x-nikon-nef", "nef"), true
			}
		}
	}

	// The list of the pieces of the picture lies at the place the head of the
	// picture names.
	if ifdOffset > uint64(len(d.head)) {
		return kind("image/tiff", "tif"), true
	}

	position := int(ifdOffset)
	if position+2 > len(d.head) {
		return kind("image/tiff", "tif"), true
	}

	count := int(d.uintAt(position, 2, bigEndian))
	if count > maximumTiffTagCount {
		return kind("image/tiff", "tif"), true
	}

	for range count {
		if position+12 > len(d.head) {
			return kind("image/tiff", "tif"), true
		}

		switch d.uintAt(position, 2, bigEndian) {
		case tiffTagSonyArw:
			return kind("image/x-sony-arw", "arw"), true
		case tiffTagAdobeDng:
			return kind("image/x-adobe-dng", "dng"), true
		}

		position += 12
	}

	return kind("image/tiff", "tif"), true
}

// isTar reports whether the bytes hold the head of an archive of the tar.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which looks for the name of the format of the archive in
// the head of it, and which weighs the head of the archive with the spaces in
// the place of the sum of it. The bytes that lie past the end of the head are
// the zeroes, the way the buffer of that library holds them.
func isTar(data []byte) bool {
	head := make([]byte, 512)
	copy(head, data)

	if string(head[257:262]) == "ustar" && (head[262] == 0x00 || head[262] == ' ') {
		return true
	}

	for _, byte := range head[257:263] {
		if byte != 0 {
			return false
		}
	}

	text := strings.TrimRight(string(head[148:154]), "\x00")
	text = strings.TrimSpace(text)

	sum, err := strconv.ParseUint(text, 8, 64)
	if err != nil {
		return false
	}

	weighed := uint64(8 * 0x20)
	for _, byte := range head[:148] {
		weighed += uint64(byte)
	}
	for _, byte := range head[156:512] {
		weighed += uint64(byte)
	}

	return sum == weighed
}
