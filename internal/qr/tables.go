/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package qr

// codewordsCount holds the number of the codewords of every version.
//
// The number holds the codewords of the data and the codewords of the error
// correction together.
//
// The rules are the ones of the specification of the QR codes.
var codewordsCount = [41]int{
	0,
	26, 44, 70, 100, 134, 172, 196, 242, 292, 346,
	404, 466, 532, 581, 655, 733, 815, 901, 991, 1085,
	1156, 1258, 1364, 1474, 1588, 1706, 1828, 1921, 2051, 2185,
	2323, 2465, 2611, 2761, 2876, 3034, 3196, 3362, 3532, 3706,
}

// blocksCount holds the number of the blocks of the error correction of every
// version, for the level M of the error correction.
//
// The rules are the ones of the specification of the QR codes.
var blocksCount = [41]int{
	0,
	1, 1, 1, 2, 2, 4, 4, 4, 5, 5,
	5, 8, 9, 9, 10, 10, 11, 13, 14, 16,
	17, 17, 18, 20, 21, 23, 25, 26, 28, 29,
	31, 33, 35, 37, 38, 40, 43, 45, 47, 49,
}

// errorCodewordsCount holds the number of the codewords of the error
// correction of every version, for the level M of the error correction.
//
// The number holds the codewords of every block together.
var errorCodewordsCount = [41]int{
	0,
	10, 16, 26, 36, 48, 64, 72, 88, 110, 130,
	150, 176, 198, 216, 240, 280, 308, 338, 364, 416,
	442, 476, 504, 560, 588, 644, 700, 728, 784, 812,
	868, 924, 980, 1036, 1064, 1120, 1204, 1260, 1316, 1372,
}

// The polynomials of the error correction of the format and of the version
// information.
//
// The rules are the ones of the specification of the QR codes.
const (
	// formatPolynomial is the polynomial of the format information.
	formatPolynomial = 0x537
	// formatMask is the mask of the format information.
	formatMask = 0x5412
	// formatPolynomialDegree is the number of the bits of the polynomial of
	// the format information.
	formatPolynomialDegree = 11
	// formatParityBits is the number of the bits of the correction of the
	// errors of the format information.
	formatParityBits = 10
	// versionPolynomial is the polynomial of the version information.
	versionPolynomial = 0x1F25
	// versionPolynomialDegree is the number of the bits of the polynomial of
	// the version information.
	versionPolynomialDegree = 13
	// versionParityBits is the number of the bits of the correction of the
	// errors of the version information.
	versionParityBits = 12
)

// symbolSize returns the number of the modules on a side of the code of the
// given version.
//
// The rules are the ones of the specification of the QR codes.
func symbolSize(version int) int {
	return version*4 + 17
}

// countBits returns the number of the bits of a number.
//
// The rules are the ones of the specification of the QR codes.
func countBits(value int) int {
	bits := 0
	for value != 0 {
		bits++
		value >>= 1
	}
	return bits
}

// ceilDiv divides two numbers and rounds the result up.
func ceilDiv(a, b int) int {
	return (a + b - 1) / b
}

// alignmentPositions returns the places of the centres of the alignment
// patterns of the code of the given version.
//
// The rules are the ones of the specification of the QR codes: the patterns
// sit on both sides of the diagonal, and the ones of the corners belong to
// the finder patterns.
func alignmentPositions(version int) [][2]int {
	if version == 1 {
		return nil
	}

	count := version/7 + 2
	size := symbolSize(version)

	intervals := ceilDiv(size-13, 2*count-2) * 2
	if size == 145 {
		intervals = 26
	}

	positions := make([]int, count)
	positions[0] = size - 7
	for i := 1; i < count-1; i++ {
		positions[i] = positions[i-1] - intervals
	}
	positions[count-1] = 6

	for i, j := 0, count-1; i < j; i, j = i+1, j-1 {
		positions[i], positions[j] = positions[j], positions[i]
	}

	out := make([][2]int, 0, count*count)
	for i := 0; i < count; i++ {
		for j := 0; j < count; j++ {
			// The corners belong to the finder patterns.
			if (i == 0 && j == 0) ||
				(i == 0 && j == count-1) ||
				(i == count-1 && j == 0) {
				continue
			}
			out = append(out, [2]int{positions[i], positions[j]})
		}
	}

	return out
}
