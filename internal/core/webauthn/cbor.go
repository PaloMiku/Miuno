/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package webauthn

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
)

// cborKind names the kind of a value of CBOR.
type cborKind int

const (
	// cborUnsigned is an unsigned integer.
	cborUnsigned cborKind = iota
	// cborNegative is a negative integer.
	cborNegative
	// cborBytes is a byte string.
	cborBytes
	// cborText is a text string.
	cborText
	// cborArray is an array.
	cborArray
	// cborMap is a map.
	cborMap
	// cborSimple is a simple value, which is a boolean or nothing.
	cborSimple
)

// cborValue is one value of CBOR.
type cborValue struct {
	// kind names the kind of the value.
	kind cborKind
	// number holds the value of an integer and of a simple value.
	number int64
	// bytes holds the value of a byte string.
	bytes []byte
	// text holds the value of a text string.
	text string
	// array holds the values of an array.
	array []cborValue
	// entries holds the entries of a map.
	entries []cborEntry
}

// cborEntry is one entry of a map of CBOR.
type cborEntry struct {
	// key is the key of the entry, which is a number.
	key int64
	// text holds the text of the key, when the key is a text.
	text string
	// isText tells whether the key of the entry is a text.
	isText bool
	// value is the value of the entry.
	value cborValue
}

// textEntry returns the value of the entry of a map whose key is the given
// text.
//
// The attestation of a credential is a map whose keys are texts.
func textEntry(value cborValue, key string) (cborValue, bool) {
	for _, entry := range value.entries {
		if entry.isText && entry.text == key {
			return entry.value, true
		}
	}
	return cborValue{}, false
}

// integer returns the value of an integer of CBOR.
func (v cborValue) integer() (int64, bool) {
	switch v.kind {
	case cborUnsigned, cborNegative:
		return v.number, true
	default:
		return 0, false
	}
}

// byteString returns the value of a byte string of CBOR.
func (v cborValue) byteString() ([]byte, bool) {
	if v.kind != cborBytes {
		return nil, false
	}
	return v.bytes, true
}

// maxCborDepth bounds how deeply a value of CBOR may nest.
//
// The read is a recursion, and the stack is memory too: a document of a
// million arrays of one entry each is a million frames of it, and the bytes
// of an authenticator come from the client. A key of a credential is a few
// levels deep at most, so the bound costs the port nothing it was given.
const maxCborDepth = 256

// cborDecoder reads the values of CBOR.
//
// The decoder reads the values one after the other, the way the package
// iso-cbor of the upstream backend does.
type cborDecoder struct {
	// data holds the bytes that are not read yet.
	data []byte
	// budget holds how many entries the read may still reserve. It starts
	// at one per byte of the document, because every entry is written with
	// at least one byte, and reserve spends it.
	budget int
	// depth holds how many values of CBOR the read is inside of.
	depth int
}

// cborDecode reads one value of CBOR out of a byte string.
//
// It fails when the byte string holds more than one value, because the port
// only reads the values that hold a whole document.
func cborDecode(data []byte) (cborValue, error) {
	d := &cborDecoder{data: data, budget: len(data)}

	value, err := d.read()
	if err != nil {
		return cborValue{}, err
	}
	if len(d.data) != 0 {
		return cborValue{}, errors.New("webauthn: the CBOR holds more than one value")
	}
	return value, nil
}

// cborSkip reads the first value of CBOR of a byte string and reports how many
// bytes it took.
//
// The upstream backend reads the values of CBOR one after the other, the way
// the package iso-cbor does, and it needs to know where a value ends.
func cborSkip(data []byte) (int, error) {
	d := &cborDecoder{data: data, budget: len(data)}

	if _, err := d.read(); err != nil {
		return 0, err
	}
	return len(data) - len(d.data), nil
}

// read reads one value of CBOR.
func (d *cborDecoder) read() (cborValue, error) {
	if d.depth >= maxCborDepth {
		return cborValue{}, errors.New("webauthn: the CBOR nests deeper than the port reads")
	}
	d.depth++
	defer func() { d.depth-- }()

	initial, err := d.byte()
	if err != nil {
		return cborValue{}, err
	}

	major := initial >> 5
	info := initial & 0x1f

	switch major {
	case 0:
		number, err := d.number(info)
		if err != nil {
			return cborValue{}, err
		}
		return cborValue{kind: cborUnsigned, number: number}, nil
	case 1:
		number, err := d.number(info)
		if err != nil {
			return cborValue{}, err
		}
		return cborValue{kind: cborNegative, number: -1 - number}, nil
	case 2:
		raw, err := d.string(info)
		if err != nil {
			return cborValue{}, err
		}
		return cborValue{kind: cborBytes, bytes: raw}, nil
	case 3:
		raw, err := d.string(info)
		if err != nil {
			return cborValue{}, err
		}
		return cborValue{kind: cborText, text: string(raw)}, nil
	case 4:
		length, err := d.length(info)
		if err != nil {
			return cborValue{}, err
		}
		items := make([]cborValue, 0, d.reserve(length))
		for i := 0; i < length; i++ {
			item, err := d.read()
			if err != nil {
				return cborValue{}, err
			}
			items = append(items, item)
		}
		return cborValue{kind: cborArray, array: items}, nil
	case 5:
		length, err := d.length(info)
		if err != nil {
			return cborValue{}, err
		}
		entries := make([]cborEntry, 0, d.reserve(length))
		for i := 0; i < length; i++ {
			key, err := d.read()
			if err != nil {
				return cborValue{}, err
			}
			entry := cborEntry{}
			switch key.kind {
			case cborUnsigned, cborNegative:
				entry.key = key.number
			case cborText:
				entry.text = key.text
				entry.isText = true
			default:
				return cborValue{}, errors.New("webauthn: the key of a map of CBOR is not a number or a text")
			}
			value, err := d.read()
			if err != nil {
				return cborValue{}, err
			}
			entry.value = value
			entries = append(entries, entry)
		}
		return cborValue{kind: cborMap, entries: entries}, nil
	case 6:
		// The value of a tag is the value that follows it.
		if _, err := d.number(info); err != nil {
			return cborValue{}, err
		}
		return d.read()
	default:
		switch info {
		case 20:
			return cborValue{kind: cborSimple, number: 0}, nil
		case 21:
			return cborValue{kind: cborSimple, number: 1}, nil
		case 22, 23:
			return cborValue{kind: cborSimple}, nil
		}
		return cborValue{}, errors.New("webauthn: the simple value of CBOR is not supported")
	}
}

// number reads the number that follows the head of a value.
func (d *cborDecoder) number(info byte) (int64, error) {
	switch {
	case info < 24:
		return int64(info), nil
	case info == 24:
		raw, err := d.bytes(1)
		if err != nil {
			return 0, err
		}
		return int64(raw[0]), nil
	case info == 25:
		raw, err := d.bytes(2)
		if err != nil {
			return 0, err
		}
		return int64(binary.BigEndian.Uint16(raw)), nil
	case info == 26:
		raw, err := d.bytes(4)
		if err != nil {
			return 0, err
		}
		return int64(binary.BigEndian.Uint32(raw)), nil
	case info == 27:
		raw, err := d.bytes(8)
		if err != nil {
			return 0, err
		}
		return int64(binary.BigEndian.Uint64(raw)), nil
	}
	return 0, errors.New("webauthn: the number of CBOR is not supported")
}

// length reads the number of the items that follow the head of a value.
func (d *cborDecoder) length(info byte) (int, error) {
	number, err := d.number(info)
	if err != nil {
		return 0, err
	}
	if number < 0 {
		return 0, errors.New("webauthn: the length of a value of CBOR is not a number")
	}
	return int(number), nil
}

// string reads the bytes of a string that follows the head of a value.
func (d *cborDecoder) string(info byte) ([]byte, error) {
	length, err := d.length(info)
	if err != nil {
		return nil, err
	}
	return d.bytes(length)
}

// reserve answers how much of a length of an array or of a map to reserve
// before the items are read.
//
// The head of a value of CBOR is nine bytes at most and the length it names
// is sixty-four bits wide, so a byte string of nine bytes can ask for four
// billion items. The decoder reads the items one at a time and stops at the
// end of the bytes it was given, so the loop is safe; the allocation that
// believes the length is not. A length that reserves four billion entries
// asks for tens of gigabytes before a single item is read, and the bytes of
// an authenticator come from the client, so those nine bytes are the client's
// to choose.
//
// The bytes left do not bound the allocation on their own, because the read
// of a value is a recursion: an array of one entry that holds an array of one
// entry holds one reserve for every level of it, and nine thousand bytes of
// heads nested in one another would ask for hundreds of megabytes. So the
// budget of the whole read is spent here instead: it starts at one entry per
// byte of the document, because every entry is written with at least one
// byte, and what the budget cannot pay is answered with what is left of it.
// The loop then reads the items it can and fails on the one that is missing,
// which is the answer the value deserves.
func (d *cborDecoder) reserve(length int) int {
	if length > d.budget {
		length = d.budget
	}
	if length < 0 {
		return 0
	}
	d.budget -= length
	return length
}

// bytes reads the given number of bytes.
func (d *cborDecoder) bytes(length int) ([]byte, error) {
	if length < 0 {
		return nil, fmt.Errorf("webauthn: the CBOR wants %d bytes, which is not a number", length)
	}
	if len(d.data) < length {
		return nil, errors.New("webauthn: the CBOR ends too early")
	}
	raw := d.data[:length]
	d.data = d.data[length:]
	return raw, nil
}

// byte reads one byte.
func (d *cborDecoder) byte() (byte, error) {
	if len(d.data) == 0 {
		return 0, errors.New("webauthn: the CBOR ends too early")
	}
	raw := d.data[0]
	d.data = d.data[1:]
	return raw, nil
}

// coseEncode writes a map of COSE.
//
// The entries are written in the order of the canonical form of CBOR, which
// sorts the keys of the map by the bytes of them.
func coseEncode(entries map[int64]cborValue) ([]byte, error) {
	items := make([]cborEntry, 0, len(entries))
	for key, value := range entries {
		items = append(items, cborEntry{key: key, value: value})
	}
	return cborEncodeMap(items)
}

// cborEncodeMap writes a map of CBOR.
//
// The keys of the map are sorted by the bytes of them, the way the form that
// the upstream backend uses sorts them, so that a key of a credential is
// written the same way twice.
func cborEncodeMap(entries []cborEntry) ([]byte, error) {
	type item struct {
		head  []byte
		entry cborEntry
	}

	items := make([]item, 0, len(entries))
	for _, entry := range entries {
		if entry.isText {
			return nil, errors.New("webauthn: the key of a map of CBOR is a text")
		}
		items = append(items, item{head: cborHead(entry.key), entry: entry})
	}

	sort.SliceStable(items, func(i, j int) bool {
		return bytes.Compare(items[i].head, items[j].head) < 0
	})

	out := cborNumber(5, int64(len(items)))
	for _, item := range items {
		out = append(out, item.head...)

		encoded, err := cborEncode(item.entry.value)
		if err != nil {
			return nil, err
		}
		out = append(out, encoded...)
	}
	return out, nil
}

// cborEncode writes one value of CBOR.
func cborEncode(value cborValue) ([]byte, error) {
	switch value.kind {
	case cborUnsigned:
		return cborNumber(0, value.number), nil
	case cborNegative:
		// The number that follows the head of a negative integer is the
		// opposite of the value, less one.
		return cborNumber(1, -1-value.number), nil
	case cborBytes:
		out := cborNumber(2, int64(len(value.bytes)))
		return append(out, value.bytes...), nil
	case cborText:
		out := cborNumber(3, int64(len(value.text)))
		return append(out, value.text...), nil
	case cborArray:
		out := cborNumber(4, int64(len(value.array)))
		for _, item := range value.array {
			encoded, err := cborEncode(item)
			if err != nil {
				return nil, err
			}
			out = append(out, encoded...)
		}
		return out, nil
	case cborMap:
		return cborEncodeMap(value.entries)
	case cborSimple:
		if value.number == 0 {
			return []byte{0xf4}, nil
		}
		return []byte{0xf5}, nil
	}
	return nil, errors.New("webauthn: the value of CBOR is not supported")
}

// cborCanonicalize writes a value of CBOR in the form that the upstream
// backend writes it.
//
// The upstream backend reads the key of a credential and writes it again, so
// that a key that is read a second time is the same one.
func cborCanonicalize(raw []byte) ([]byte, error) {
	value, err := cborDecode(raw)
	if err != nil {
		return nil, err
	}
	return cborEncode(value)
}

// cborHead writes the head of a value whose number is a key.
func cborHead(number int64) []byte {
	if number >= 0 {
		return cborNumber(0, number)
	}
	return cborNumber(1, -1-number)
}

// cborNumber writes the head of a value of a major type.
func cborNumber(major byte, number int64) []byte {
	switch {
	case number < 24:
		return []byte{major<<5 | byte(number)}
	case number < 1<<8:
		return []byte{major<<5 | 24, byte(number)}
	case number < 1<<16:
		raw := make([]byte, 2)
		binary.BigEndian.PutUint16(raw, uint16(number))
		return append([]byte{major<<5 | 25}, raw...)
	case number < 1<<32:
		raw := make([]byte, 4)
		binary.BigEndian.PutUint32(raw, uint32(number))
		return append([]byte{major<<5 | 26}, raw...)
	default:
		raw := make([]byte, 8)
		binary.BigEndian.PutUint64(raw, uint64(number))
		return append([]byte{major<<5 | 27}, raw...)
	}
}
