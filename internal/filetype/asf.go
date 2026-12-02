/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package filetype

// The number of the heads of the objects of the head of the file of the ASF
// that the port looks at.
const maximumAsfHeaderObjectCount = 512

// The names of the objects of the head of the file of the ASF.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which looks for the object of the kind of the stream and
// for the kind of the stream in it.
var (
	asfStreamProperties = []byte{
		0x91, 0x07, 0xdc, 0xb7, 0xb7, 0xa9, 0xcf, 0x11,
		0x8e, 0xe6, 0x00, 0xc0, 0x0c, 0x20, 0x53, 0x65,
	}
	asfStreamTypeAudio = []byte{
		0x40, 0x9e, 0x69, 0xf8, 0x4d, 0x5b, 0xcf, 0x11,
		0xa8, 0xfd, 0x00, 0x80, 0x5f, 0x5c, 0x44, 0x2b,
	}
	asfStreamTypeVideo = []byte{
		0xc0, 0xef, 0x19, 0xbc, 0x4d, 0x5b, 0xcf, 0x11,
		0xa8, 0xfd, 0x00, 0x80, 0x5f, 0x5c, 0x44, 0x2b,
	}
)

// detectAsf tells the kind of the contents of a file of the ASF, which may be
// a movie or a sound.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which reads the heads of the objects of the head of the
// file and looks for the kind of the stream in them.
func (d *detector) detectAsf() (Kind, bool) {
	// The head of the file of the ASF begins with thirty bytes of the
	// prelude, and the objects of the head of it follow it.
	position := 30

	for range maximumAsfHeaderObjectCount {
		if position+24 > len(d.head) {
			break
		}

		name := d.head[position : position+16]
		size := d.uintAt(position+16, 8, false)

		if size < 24 {
			return kind("", ""), false
		}

		payload := int(size) - 24

		if string(name) == string(asfStreamProperties) {
			if position+24+16 > len(d.head) {
				break
			}

			streamType := d.head[position+24 : position+40]

			switch string(streamType) {
			case string(asfStreamTypeAudio):
				return kind("audio/x-ms-asf", "asf"), true
			case string(asfStreamTypeVideo):
				return kind("video/x-ms-asf", "asf"), true
			}

			break
		}

		position += 24 + payload
	}

	return kind("application/vnd.ms-asf", "asf"), true
}
