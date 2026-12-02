/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package qr

import "fmt"

// The mode of the byte mode and the padding of the data.
//
// The rules are the ones of the specification of the QR codes.
const (
	// padCodeword is the first of the two codewords that pad the data.
	padCodeword = 0xEC
	// padCodewordAlt is the second of the two codewords that pad the data.
	padCodewordAlt = 0x11
)

// bitBuffer holds the bits of the codewords of the data.
type bitBuffer struct {
	bits []bool
}

// put appends the bits of a number to the buffer.
//
// The bits are appended from the highest one to the lowest one.
func (b *bitBuffer) put(value, length int) {
	for i := length - 1; i >= 0; i-- {
		b.bits = append(b.bits, (value>>i)&1 == 1)
	}
}

// putBit appends one bit to the buffer.
func (b *bitBuffer) putBit(value bool) {
	b.bits = append(b.bits, value)
}

// length returns the number of the bits of the buffer.
func (b *bitBuffer) length() int {
	return len(b.bits)
}

// bytes returns the bytes of the buffer.
//
// The bits that are left over at the end are dropped.
func (b *bitBuffer) bytes() []byte {
	out := make([]byte, (len(b.bits)+7)/8)

	for i, bit := range b.bits {
		if bit {
			out[i/8] |= 1 << (7 - i%8)
		}
	}

	return out
}

// createCodewords returns the codewords of the data and of the error
// correction of the code.
//
// The rules are the ones of the specification of the QR codes: the data of
// the pieces of the text is padded with the terminator and with the pad
// codewords, split into the blocks of the error correction, and the
// codewords of the blocks are woven together.
func createCodewords(segs []segment, version int) ([]byte, error) {
	total := codewordsCount[version]
	errors := errorCodewordsCount[version]
	blocks := blocksCount[version]

	dataTotal := total - errors
	dataBits := dataTotal * 8

	buffer := &bitBuffer{}

	// The mode of every piece of the text and the count of its characters.
	for _, s := range segs {
		buffer.put(s.mode.indicator(), 4)
		buffer.put(s.length, s.mode.charCountBits(version))

		s.write(buffer)
	}

	// The terminator.
	if buffer.length()+4 <= dataBits {
		buffer.put(0, 4)
	}

	// The padding to a whole number of bytes.
	for buffer.length()%8 != 0 {
		buffer.putBit(false)
	}

	// The pad codewords.
	for i := 0; buffer.length() < dataBits; i++ {
		if i%2 == 1 {
			buffer.put(padCodewordAlt, 8)
		} else {
			buffer.put(padCodeword, 8)
		}
	}

	raw := buffer.bytes()
	if len(raw) != dataTotal {
		return nil, fmt.Errorf("qr: the data of the code has the wrong size")
	}

	// The blocks of the error correction.
	//
	// The blocks that are left over hold one codeword of the data more than
	// the others.
	blocksInGroup2 := total % blocks
	blocksInGroup1 := blocks - blocksInGroup2

	totalPerBlock := total / blocks
	dataPerBlock1 := dataTotal / blocks
	dataPerBlock2 := dataPerBlock1 + 1

	errorPerBlock := totalPerBlock - dataPerBlock1

	dataBlocks := make([][]byte, blocks)
	errorBlocks := make([][]byte, blocks)

	offset := 0
	longest := dataPerBlock1

	for b := 0; b < blocks; b++ {
		size := dataPerBlock1
		if b >= blocksInGroup1 {
			size = dataPerBlock2
		}

		if size > longest {
			longest = size
		}

		dataBlocks[b] = raw[offset : offset+size]
		offset += size

		errorBlocks[b] = reedSolomonEncode(dataBlocks[b], errorPerBlock)
	}

	// The codewords of the blocks are woven together.
	out := make([]byte, 0, total)

	for i := 0; i < longest; i++ {
		for b := 0; b < blocks; b++ {
			if i < len(dataBlocks[b]) {
				out = append(out, dataBlocks[b][i])
			}
		}
	}

	for i := 0; i < errorPerBlock; i++ {
		for b := 0; b < blocks; b++ {
			out = append(out, errorBlocks[b][i])
		}
	}

	return out, nil
}
