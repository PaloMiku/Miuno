/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package identicon

import (
	"math"
	"strconv"
	"unicode/utf16"
)

// The numbers of the generator of the upstream backend.
//
// The rules are the ones of the library random-seed of Node, which is the
// library that the upstream gen-identicon.ts draws with. The generator of the
// numbers is the one of George Marsaglia, whose method is called
// Multiply-With-Carry, and the hash of its state is the one of Johannes
// Baagoe, whose name is Mash.
const (
	// order is the number of the values of the entropy of the generator.
	order = 48
	// multiplier is the multiplier of the generator of the numbers.
	multiplier = 1768863
	// twoTo32 is the number two to the power of thirty two.
	twoTo32 = 4294967296
	// twoToMinus32 is the number two to the power of minus thirty two.
	twoToMinus32 = 2.3283064365386963e-10
	// twoTo53 is the number two to the power of fifty three.
	twoTo53 = 1.1102230246251565e-16
	// half is the number of the bits of the second half of a number of
	// thirty two bits.
	half = 2147483648
)

// mash is the hash of the state of the generator.
//
// The rules are the ones of the library random-seed of Node, which evolves the
// state of the generator with this hash.
type mash struct {
	// n is the state of the hash.
	n float64
}

// reset returns the hash to its first state.
//
// The rules are the ones of the library random-seed of Node, which returns the
// hash to its first state when it is given nothing.
func (m *mash) reset() {
	m.n = 0xefc8249d
}

// hash evolves the state of the hash with the given text and returns the
// number that lies in [0,1).
//
// The rules are the ones of the library random-seed of Node: the text is read
// as the units of UTF-16, the way the library of Node reads it, and a text that
// holds nothing returns the hash to its first state.
func (m *mash) hash(text string) float64 {
	if text == "" {
		m.reset()
		return 0
	}

	for _, unit := range utf16Units(text) {
		m.n += float64(unit)

		h := 0.02519603282416938 * m.n
		m.n = toUint32(h)
		h -= m.n
		h *= m.n
		m.n = toUint32(h)
		h -= m.n
		m.n += h * twoTo32
	}

	return toUint32(m.n) * twoToMinus32
}

// hashNumber evolves the state of the hash with the given number and returns
// the number that lies in [0,1).
//
// The rules are the ones of the library random-seed of Node, which reads the
// number as its text and which returns the hash to its first state when the
// number is zero.
func (m *mash) hashNumber(value int) float64 {
	if value == 0 {
		m.reset()
		return 0
	}

	return m.hash(strconv.Itoa(value))
}

// generator is the generator of the numbers of the upstream backend.
//
// The rules are the ones of the library random-seed of Node, which the
// upstream gen-identicon.ts draws with.
type generator struct {
	// hash is the hash of the state of the generator.
	hash mash
	// s holds the values of the entropy of the generator.
	s [order]float64
	// c is the carry of the generator of the numbers.
	c int32
	// p is the place of the value of the entropy that the generator reads.
	p int
}

// newGenerator returns the generator of the given seed.
//
// The rules are the ones of the library random-seed of Node, which fills the
// entropy of the generator with the hash of a space and which then pours the
// seed into it.
func newGenerator(seed string) *generator {
	g := &generator{p: order}

	g.hash.reset()
	for i := range g.s {
		g.s[i] = g.hash.hash(" ")
	}
	g.c = 1

	g.hashSeed(seed)

	return g
}

// hashSeed pours the seed into the entropy of the generator.
//
// The rules are the ones of the library random-seed of Node: the seed is
// cleaned first, the hash of the whole of it follows, and the hash of the
// number of every character of it is poured into every value of the entropy,
// once for every value of the entropy.
func (g *generator) hashSeed(seed string) {
	seed = cleanString(seed)

	g.hash.hash(seed)

	for _, unit := range utf16Units(seed) {
		for j := range g.s {
			g.s[j] -= g.hash.hashNumber(int(unit))
			if g.s[j] < 0 {
				g.s[j]++
			}
		}
	}
}

// raw returns the next number of the generator, which lies in [0,1).
//
// The rules are the ones of the library random-seed of Node, which uses the
// method of Multiply-With-Carry and which keeps the carry of it.
func (g *generator) raw() float64 {
	g.p++
	if g.p >= order {
		g.p = 0
	}

	t := multiplier*g.s[g.p] + float64(g.c)*twoToMinus32
	carry := toInt32(t)
	g.s[g.p] = t - float64(carry)
	g.c = carry

	return g.s[g.p]
}

// number returns the next number of the generator, which lies in [0,range).
//
// The rules are the ones of the library random-seed of Node, which takes two
// numbers of the generator for every number it returns.
func (g *generator) number(given float64) float64 {
	low := g.raw()
	high := g.raw()

	return math.Floor(given * (low + float64(toInt32(high*0x200000))*twoTo53))
}

// cleanString returns the seed as the library random-seed of Node reads it.
//
// The rules are the ones of the library random-seed of Node: the spaces around
// the seed are gone, the control characters are gone, and the space that
// follows a line is gone.
func cleanString(seed string) string {
	seed = trimSpaces(seed)
	seed = removeControls(seed)

	return replaceFirstNewlineSpace(seed)
}

// trimSpaces returns the text without the spaces around it.
//
// The rules are the ones of the library random-seed of Node, which knows the
// spaces of the language of the library of Node.
func trimSpaces(text string) string {
	units := utf16Units(text)

	start := 0
	for start < len(units) && isSpace(units[start]) {
		start++
	}

	end := len(units)
	for end > start && isSpace(units[end-1]) {
		end--
	}

	return string(utf16.Decode(units[start:end]))
}

// removeControls returns the text without the control characters of it.
//
// The rules are the ones of the library random-seed of Node, which removes the
// characters that lie between the null and the unit that lies before the
// space.
func removeControls(text string) string {
	units := utf16Units(text)

	kept := units[:0:0]
	for _, unit := range units {
		if unit < 0x20 {
			continue
		}
		kept = append(kept, unit)
	}

	return string(utf16.Decode(kept))
}

// replaceFirstNewlineSpace returns the text without the space that follows
// its first line.
//
// The rules are the ones of the library random-seed of Node, which removes the
// space of the first line only.
func replaceFirstNewlineSpace(text string) string {
	units := utf16Units(text)

	for i := 0; i+1 < len(units); i++ {
		if units[i] == '\n' && units[i+1] == ' ' {
			units[i+1] = '\n'
			break
		}
	}

	return string(utf16.Decode(units))
}

// isSpace reports whether the unit is a space of the language of the library
// of Node.
//
// The rules are the ones of the language of the library random-seed of Node,
// which knows the spaces of the Unicode and the byte order mark as well.
func isSpace(unit uint16) bool {
	switch unit {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00a0, 0x1680,
		0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}

	return unit >= 0x2000 && unit <= 0x200a
}

// utf16Units returns the text as the units of UTF-16.
//
// The rules are the ones of the language of the library random-seed of Node,
// which reads the text as the units of UTF-16.
func utf16Units(text string) []uint16 {
	return utf16.Encode([]rune(text))
}

// toUint32 returns the number as an unsigned number of thirty two bits.
//
// The rules are the ones of the language of the library random-seed of Node,
// which cuts the part of the number that lies behind the point and which keeps
// the rest of it.
func toUint32(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}

	rest := math.Mod(math.Trunc(value), twoTo32)
	if rest < 0 {
		rest += twoTo32
	}

	return rest
}

// toInt32 returns the number as a signed number of thirty two bits.
//
// The rules are the ones of the language of the library random-seed of Node,
// which reads the number as a signed one.
func toInt32(value float64) int32 {
	rest := toUint32(value)
	if rest >= half {
		rest -= twoTo32
	}

	return int32(rest)
}
