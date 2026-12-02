/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package qr

// The arithmetic of the field of the error correction.
//
// The rules are the ones of the specification of the QR codes: the field holds
// 256 elements, and the product of two of them is the product of the
// exponents of them, the exponents being taken modulo 255.

// expTable holds the powers of the generator of the field.
//
// The table holds every power twice, so that the product of two elements may
// be looked up without a remainder.
var expTable [512]byte

// logTable holds the exponents of the elements of the field.
var logTable [256]byte

func init() {
	x := 1
	for i := 0; i < 255; i++ {
		expTable[i] = byte(x)
		logTable[x] = byte(i)

		x <<= 1
		if x&0x100 != 0 {
			// The field of the QR codes uses the arithmetic of the
			// polynomial 100011101.
			x ^= 0x11D
		}
	}

	for i := 255; i < 512; i++ {
		expTable[i] = expTable[i-255]
	}
}

// galoisMul multiplies two elements of the field.
func galoisMul(x, y byte) byte {
	if x == 0 || y == 0 {
		return 0
	}
	return expTable[int(logTable[x])+int(logTable[y])]
}

// galoisExp returns the power of the generator of the field.
func galoisExp(n int) byte {
	return expTable[n]
}

// polynomialMul multiplies two polynomials of the field.
//
// The coefficients of the polynomials are the elements of the field, and the
// first coefficient is the highest one.
func polynomialMul(p1, p2 []byte) []byte {
	coeff := make([]byte, len(p1)+len(p2)-1)

	for i := range p1 {
		for j := range p2 {
			coeff[i+j] ^= galoisMul(p1[i], p2[j])
		}
	}

	return coeff
}

// polynomialMod returns the remainder of the division of two polynomials of
// the field.
func polynomialMod(dividend, divisor []byte) []byte {
	result := append([]byte(nil), dividend...)

	for len(result) >= len(divisor) {
		coeff := result[0]

		for i := range divisor {
			result[i] ^= galoisMul(divisor[i], coeff)
		}

		offset := 0
		for offset < len(result) && result[offset] == 0 {
			offset++
		}
		result = result[offset:]
	}

	return result
}

// generatorPolynomial returns the polynomial of the generator of the error
// correction of the given degree.
func generatorPolynomial(degree int) []byte {
	poly := []byte{1}

	for i := 0; i < degree; i++ {
		poly = polynomialMul(poly, []byte{1, galoisExp(i)})
	}

	return poly
}

// reedSolomonEncode returns the codewords of the error correction of a block
// of the data.
//
// The rules are the ones of the specification of the QR codes: the codewords
// are the remainder of the division of the block by the polynomial of the
// generator.
func reedSolomonEncode(data []byte, degree int) []byte {
	generator := generatorPolynomial(degree)

	padded := make([]byte, len(data)+degree)
	copy(padded, data)

	remainder := polynomialMod(padded, generator)

	out := make([]byte, degree)
	copy(out[degree-len(remainder):], remainder)

	return out
}
