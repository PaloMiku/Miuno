/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package qr

import (
	"math"
)

// The weights of the punishment of the shapes that the readers dislike.
//
// The rules are the ones of the specification of the QR codes.
const (
	weightN1 = 3
	weightN2 = 3
	weightN3 = 40
	weightN4 = 10
)

// symbol holds the modules of a code while it is built.
//
// The modules that the patterns of the code own are reserved, so that the
// mask of the data leaves them alone.
type symbol struct {
	size     int
	modules  [][]bool
	reserved [][]bool
}

// newSymbol returns an empty symbol of the given size.
func newSymbol(size int) *symbol {
	s := &symbol{
		size:     size,
		modules:  make([][]bool, size),
		reserved: make([][]bool, size),
	}

	for row := range s.modules {
		s.modules[row] = make([]bool, size)
		s.reserved[row] = make([]bool, size)
	}

	return s
}

// set puts a module of the symbol.
//
// The module is reserved when the flag is true.
func (s *symbol) set(row, col int, value, reserved bool) {
	s.modules[row][col] = value
	if reserved {
		s.reserved[row][col] = true
	}
}

// get returns a module of the symbol.
func (s *symbol) get(row, col int) bool {
	return s.modules[row][col]
}

// isReserved tells whether a module of the symbol belongs to a pattern of the
// code.
func (s *symbol) isReserved(row, col int) bool {
	return s.reserved[row][col]
}

// xor flips a module of the symbol.
func (s *symbol) xor(row, col int, value bool) {
	if value {
		s.modules[row][col] = !s.modules[row][col]
	}
}

// createSymbolWithMask draws the code of the given codewords and returns the
// mask that was applied to it.
//
// The rules are the ones of the specification of the QR codes: the patterns of
// the code are drawn first, then the codewords are laid out in the zigzag of
// the data, and the mask that the least punishment earns is applied to the
// data.
func createSymbolWithMask(codewords []byte, version int) (*Matrix, int, error) {
	size := symbolSize(version)

	s := newSymbol(size)

	setupFinderPattern(s)
	setupTimingPattern(s)
	setupAlignmentPattern(s, version)

	// The information of the format is drawn once with a dummy mask, so that
	// its modules are reserved and the mask of the data leaves them alone.
	setupFormatInfo(s, 0)

	if version >= 7 {
		setupVersionInfo(s, version)
	}

	setupData(s, codewords)

	mask := bestMask(s)

	applyMask(s, mask)

	// The information of the format is drawn again with the mask that was
	// chosen.
	setupFormatInfo(s, mask)

	modules := make([][]bool, size)
	for row := range s.modules {
		modules[row] = make([]bool, size)
		copy(modules[row], s.modules[row])
	}

	return &Matrix{Size: size, Modules: modules}, mask, nil
}

// setupFinderPattern draws the three patterns that find the code.
//
// The rules are the ones of the specification of the QR codes.
func setupFinderPattern(s *symbol) {
	size := s.size

	positions := [][2]int{
		{0, 0},
		{size - 7, 0},
		{0, size - 7},
	}

	for _, pos := range positions {
		row, col := pos[0], pos[1]

		for r := -1; r <= 7; r++ {
			if row+r <= -1 || size <= row+r {
				continue
			}

			for c := -1; c <= 7; c++ {
				if col+c <= -1 || size <= col+c {
					continue
				}

				dark := (r >= 0 && r <= 6 && (c == 0 || c == 6)) ||
					(c >= 0 && c <= 6 && (r == 0 || r == 6)) ||
					(r >= 2 && r <= 4 && c >= 2 && c <= 4)

				s.set(row+r, col+c, dark, true)
			}
		}
	}
}

// setupTimingPattern draws the lines of the timing.
//
// The rules are the ones of the specification of the QR codes.
func setupTimingPattern(s *symbol) {
	size := s.size

	for r := 8; r < size-8; r++ {
		value := r%2 == 0
		s.set(r, 6, value, true)
		s.set(6, r, value, true)
	}
}

// setupAlignmentPattern draws the patterns that align the code.
//
// The rules are the ones of the specification of the QR codes.
func setupAlignmentPattern(s *symbol, version int) {
	for _, pos := range alignmentPositions(version) {
		row, col := pos[0], pos[1]

		for r := -2; r <= 2; r++ {
			for c := -2; c <= 2; c++ {
				dark := r == -2 || r == 2 || c == -2 || c == 2 || (r == 0 && c == 0)

				s.set(row+r, col+c, dark, true)
			}
		}
	}
}

// setupVersionInfo draws the information of the version.
//
// The rules are the ones of the specification of the QR codes.
func setupVersionInfo(s *symbol, version int) {
	size := s.size
	bits := versionInfoBits(version)

	for i := 0; i < 18; i++ {
		row := i / 3
		col := i%3 + size - 8 - 3
		mod := (bits>>i)&1 == 1

		s.set(row, col, mod, true)
		s.set(col, row, mod, true)
	}
}

// setupFormatInfo draws the information of the format.
//
// The rules are the ones of the specification of the QR codes: the level of the
// error correction is the one of the codes of this package, so that only the
// mask takes a place in the data.
func setupFormatInfo(s *symbol, mask int) {
	size := s.size
	bits := formatInfoBits(mask)

	for i := 0; i < 15; i++ {
		mod := (bits>>i)&1 == 1

		// The line that stands upright.
		switch {
		case i < 6:
			s.set(i, 8, mod, true)
		case i < 8:
			s.set(i+1, 8, mod, true)
		default:
			s.set(size-15+i, 8, mod, true)
		}

		// The line that lies down.
		switch {
		case i < 8:
			s.set(8, size-i-1, mod, true)
		case i < 9:
			s.set(8, 15-i-1+1, mod, true)
		default:
			s.set(8, 15-i-1, mod, true)
		}
	}

	// The module that is always dark.
	s.set(size-8, 8, true, true)
}

// setupData lays the codewords out in the zigzag of the data.
//
// The rules are the ones of the specification of the QR codes: the codewords
// go from the last line to the first one, in pairs of lines, and the direction
// changes at every border of the code.
func setupData(s *symbol, data []byte) {
	size := s.size

	inc := -1
	row := size - 1
	bitIndex := 7
	byteIndex := 0

	for col := size - 1; col > 0; col -= 2 {
		if col == 6 {
			col--
		}

		for {
			for c := 0; c < 2; c++ {
				if s.isReserved(row, col-c) {
					continue
				}

				dark := false
				if byteIndex < len(data) {
					dark = (data[byteIndex]>>bitIndex)&1 == 1
				}

				s.set(row, col-c, dark, false)

				bitIndex--
				if bitIndex == -1 {
					byteIndex++
					bitIndex = 7
				}
			}

			row += inc

			if row < 0 || size <= row {
				row -= inc
				inc = -inc
				break
			}
		}
	}
}

// formatInfoBits returns the bits of the information of the format.
//
// The rules are the ones of the specification of the QR codes: the bits hold
// the level of the error correction and the mask, they hold the bits of the
// correction of the errors of the BCH code, and they are turned about by a
// mask that keeps them from being all zero.
func formatInfoBits(mask int) int {
	// The level of the error correction of the codes of this package is the
	// one whose bits are zero.
	data := mask

	d := data << formatParityBits
	for countBits(d)-formatPolynomialDegree >= 0 {
		d ^= formatPolynomial << (countBits(d) - formatPolynomialDegree)
	}

	return ((data << formatParityBits) | d) ^ formatMask
}

// versionInfoBits returns the bits of the information of the version.
//
// The rules are the ones of the specification of the QR codes: the bits hold
// the version and the bits of the correction of the errors of the BCH code.
func versionInfoBits(version int) int {
	d := version << versionParityBits
	for countBits(d)-versionPolynomialDegree >= 0 {
		d ^= versionPolynomial << (countBits(d) - versionPolynomialDegree)
	}

	return (version << versionParityBits) | d
}

// maskAt tells whether a module of the data is turned about by the given
// mask.
//
// The rules are the ones of the specification of the QR codes.
func maskAt(mask, row, col int) bool {
	switch mask {
	case 0:
		return (row+col)%2 == 0
	case 1:
		return row%2 == 0
	case 2:
		return col%3 == 0
	case 3:
		return (row+col)%3 == 0
	case 4:
		return (row/2+col/3)%2 == 0
	case 5:
		return (row*col)%2+(row*col)%3 == 0
	case 6:
		return ((row*col)%2+(row*col)%3)%2 == 0
	case 7:
		return ((row*col)%3+(row+col)%2)%2 == 0
	}

	return false
}

// applyMask turns about the modules of the data that the given mask owns.
//
// The rules are the ones of the specification of the QR codes: the modules of
// the patterns of the code keep their value.
func applyMask(s *symbol, mask int) {
	size := s.size

	for col := 0; col < size; col++ {
		for row := 0; row < size; row++ {
			if s.isReserved(row, col) {
				continue
			}

			s.xor(row, col, maskAt(mask, row, col))
		}
	}
}

// bestMask returns the mask that the least punishment earns.
//
// The rules are the ones of the specification of the QR codes.
func bestMask(s *symbol) int {
	best := 0
	lowest := -1

	for mask := 0; mask < 8; mask++ {
		setupFormatInfo(s, mask)
		applyMask(s, mask)

		points := penalty(s)

		// The mask turns the modules about a second time, which undoes it.
		applyMask(s, mask)

		if lowest < 0 || points < lowest {
			lowest = points
			best = mask
		}
	}

	return best
}

// penalty returns the punishment of the shapes that the readers dislike.
//
// The rules are the ones of the specification of the QR codes.
func penalty(s *symbol) int {
	return penaltyN1(s) + penaltyN2(s) + penaltyN3(s) + penaltyN4(s)
}

// penaltyN1 punishes the lines of five modules of the same colour and more.
//
// The rules are the ones of the specification of the QR codes.
func penaltyN1(s *symbol) int {
	size := s.size
	points := 0

	for row := 0; row < size; row++ {
		sameCol, sameRow := 0, 0
		lastCol, lastRow := false, false
		first := true

		for col := 0; col < size; col++ {
			module := s.get(row, col)
			if !first && module == lastCol {
				sameCol++
			} else {
				if sameCol >= 5 {
					points += weightN1 + (sameCol - 5)
				}
				lastCol = module
				sameCol = 1
			}

			module = s.get(col, row)
			if !first && module == lastRow {
				sameRow++
			} else {
				if sameRow >= 5 {
					points += weightN1 + (sameRow - 5)
				}
				lastRow = module
				sameRow = 1
			}

			first = false
		}

		if sameCol >= 5 {
			points += weightN1 + (sameCol - 5)
		}
		if sameRow >= 5 {
			points += weightN1 + (sameRow - 5)
		}
	}

	return points
}

// penaltyN2 punishes the squares of four modules of the same colour.
//
// The rules are the ones of the specification of the QR codes.
func penaltyN2(s *symbol) int {
	size := s.size
	points := 0

	for row := 0; row < size-1; row++ {
		for col := 0; col < size-1; col++ {
			last := 0
			if s.get(row, col) {
				last++
			}
			if s.get(row, col+1) {
				last++
			}
			if s.get(row+1, col) {
				last++
			}
			if s.get(row+1, col+1) {
				last++
			}

			if last == 4 || last == 0 {
				points++
			}
		}
	}

	return points * weightN2
}

// penaltyN3 punishes the shapes of one to three to one to one.
//
// The rules are the ones of the specification of the QR codes.
func penaltyN3(s *symbol) int {
	size := s.size
	points := 0

	for row := 0; row < size; row++ {
		bitsCol, bitsRow := 0, 0

		for col := 0; col < size; col++ {
			value := 0
			if s.get(row, col) {
				value = 1
			}
			bitsCol = ((bitsCol << 1) & 0x7FF) | value
			if col >= 10 && (bitsCol == 0x5D0 || bitsCol == 0x05D) {
				points++
			}

			value = 0
			if s.get(col, row) {
				value = 1
			}
			bitsRow = ((bitsRow << 1) & 0x7FF) | value
			if col >= 10 && (bitsRow == 0x5D0 || bitsRow == 0x05D) {
				points++
			}
		}
	}

	return points * weightN3
}

// penaltyN4 punishes the codes whose dark modules are not half of them.
//
// The rules are the ones of the specification of the QR codes.
func penaltyN4(s *symbol) int {
	dark := 0
	total := s.size * s.size

	for row := 0; row < s.size; row++ {
		for col := 0; col < s.size; col++ {
			if s.get(row, col) {
				dark++
			}
		}
	}

	k := absInt(int(math.Ceil(float64(dark*100)/float64(total)/5)) - 10)

	return k * weightN4
}

// absInt returns a number without its sign.
func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// String returns the modules of the code as a picture of text.
//
// The rules are the ones of the specification of the QR codes: a dark module
// is a full stop and a light one is a space.
func (m *Matrix) String() string {
	out := ""

	for row := 0; row < m.Size; row++ {
		for col := 0; col < m.Size; col++ {
			if m.Modules[row][col] {
				out += "##"
			} else {
				out += "  "
			}
		}

		out += "\n"
	}

	return out
}
