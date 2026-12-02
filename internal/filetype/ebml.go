/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package filetype

// The kinds of the files of the container of the EBML.
const (
	ebmlDocType   = 0x4282
	ebmlMaxLength = 64
)

// detectEbml tells the kind of the contents of a file of the container of the
// EBML by the name of the kind of the document of it.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which reads the head of the container and looks for the
// name of the kind of the document in it.
func (d *detector) detectEbml() (Kind, bool) {
	docType, ok := d.ebmlDocType()
	if !ok {
		return kind("", ""), false
	}

	switch docType {
	case "webm":
		return kind("video/webm", "webm"), true
	case "matroska":
		return kind("video/matroska", "mkv"), true
	}

	return kind("", ""), false
}

// ebmlDocType returns the name of the kind of the document of a file of the
// container of the EBML.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which reads the elements of the head of the container and
// which stops at the name of the kind of the document.
func (d *detector) ebmlDocType() (string, bool) {
	_, header, payload, ok := d.ebmlElement(0)
	if !ok {
		return "", false
	}

	position := header
	end := header + payload

	for position < end {
		id, elementHeader, elementSize, ok := d.ebmlElement(position)
		if !ok {
			return "", false
		}

		if id == ebmlDocType {
			if elementSize > ebmlMaxLength {
				return "", false
			}
			return d.stringAt(position+elementHeader, elementSize), true
		}

		position += elementHeader + elementSize
	}

	return "", false
}

// ebmlElement reads the name and the size of an element of the container of
// the EBML at the offset.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which reads the name of the element as the number of the
// bytes that begin it, and the size of it as the number of the bytes that
// follow it.
func (d *detector) ebmlElement(offset int) (uint64, int, int, bool) {
	id, ok := d.ebmlField(offset)
	if !ok {
		return 0, 0, 0, false
	}

	lengthField, ok := d.ebmlField(offset + len(id))
	if !ok {
		return 0, 0, 0, false
	}

	// The first bit of the size of the element tells whether the size is of
	// one byte, of two bytes and so on.
	length := 0
	for index, byte := range lengthField {
		if byte&0x80 != 0 {
			length = index + 1
			break
		}
	}
	if length == 0 {
		return 0, 0, 0, false
	}

	// The first bit of the size is the mark of the order of the bytes, and it
	// is not a part of the size itself.
	size := uint64(lengthField[0]&(0xff>>length)) << (8 * (length - 1))
	for index := 1; index < length; index++ {
		size = size<<8 | uint64(lengthField[index])
	}

	return ebmlID(id), len(id) + length, int(size), true
}

// ebmlField reads the bytes of the name or of the size of an element of the
// container of the EBML at the offset.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which reads the first byte of the field and counts the
// zeroes that begin it.
func (d *detector) ebmlField(offset int) ([]byte, bool) {
	first, ok := d.byteAt2(offset)
	if !ok {
		return nil, false
	}

	length := 1
	mask := byte(0x80)
	for first&mask == 0 && mask != 0 {
		length++
		mask >>= 1
	}
	if length > 4 {
		return nil, false
	}

	field := make([]byte, length)
	for index := range length {
		byte, ok := d.byteAt2(offset + index)
		if !ok {
			return nil, false
		}
		field[index] = byte
	}

	return field, true
}

// byteAt2 returns the byte of the file at the offset, and reports whether the
// file holds it.
func (d *detector) byteAt2(offset int) (byte, bool) {
	if offset < 0 || offset >= len(d.head) {
		return 0, false
	}
	return d.head[offset], true
}

// ebmlID returns the name of an element of the container of the EBML as the
// number of its bytes.
func ebmlID(field []byte) uint64 {
	value := uint64(0)
	for _, byte := range field {
		value = value<<8 | uint64(byte)
	}
	return value
}
