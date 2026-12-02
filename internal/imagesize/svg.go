/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package imagesize

import (
	"regexp"
	"strconv"
	"strings"
)

// The number of the bytes of the head of a picture of the SVG that the port
// reads.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which reads the head of the picture of the SVG only.
const maximumSVGHead = 1024 * 10

// The shapes of the head of a picture of the SVG.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which reads the declaration of the document, the comments,
// the instructions and the declaration of the type of the document, and then
// the element at the root of it with the attributes of it.
var (
	svgProlog    = regexp.MustCompile(`^(?:\s+|<\?[\s\S]*?\?>|<!--(?:[^-]|-[^-]|--[^>])*-->|<!\[CDATA\[[\s\S]*?\]\]>|<![A-Za-z][^[>]*(?:\[[\s\S]*?\][^>]*)?>)*`)
	svgRoot      = regexp.MustCompile(`^<([a-zA-Z_:][a-zA-Z0-9:._-]*)((?:\s+[a-zA-Z_:][a-zA-Z0-9:._-]*(?:\s*=\s*(?:[^"'=<>` + "`" + `\x00-\x20]+|'[^']*'|"[^"]*"))?)*)\s*/?>`)
	svgAttribute = regexp.MustCompile(`\s+([a-zA-Z_:][a-zA-Z0-9:._-]*)(?:\s*=\s*(?:([^"'=<>` + "`" + `\x00-\x20]+)|'([^']*)'|"([^"]*)"))?`)
)

// The units of the size of a picture of the SVG.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which looks at the end of the text of the size.
var svgUnits = regexp.MustCompile(`in$|mm$|cm$|pt$|pc$|px$|em$|ex$`)

// sizeOfSVG returns the size of a picture of the SVG.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend: the width and the height of the picture are read from the
// attributes of the element at the root of the document, and the box of the
// view of it is read when they are not there.
func sizeOfSVG(head []byte) (Size, bool) {
	// The mark of the order of the bytes of the UTF-8 lies before the
	// document, and the library of the upstream backend skips it.
	start := 0
	if len(head) >= 3 && head[0] == 0xef && head[1] == 0xbb && head[2] == 0xbf {
		start = 3
	}

	end := min(len(head), start+maximumSVGHead)
	text := string(head[start:end])

	// The declaration of the document, the comments and the instructions lie
	// before the element at the root of it.
	prolog := svgProlog.FindString(text)

	root := svgRoot.FindStringSubmatch(text[len(prolog):])
	if root == nil {
		return Size{}, false
	}

	// The element at the root of the document must be the element of the SVG.
	tag := root[1]
	if tag != "svg" && !strings.HasSuffix(tag, ":svg") {
		return Size{}, false
	}

	attributes := map[string]string{}
	for _, match := range svgAttribute.FindAllStringSubmatchIndex(root[2], -1) {
		value := ""
		for group := 2; group <= 4; group++ {
			start, end := match[2*group], match[2*group+1]
			if start < 0 {
				continue
			}
			value = root[2][start:end]
			break
		}
		attributes[root[2][match[2]:match[3]]] = value
	}

	width := attributes["width"]
	height := attributes["height"]
	viewBox := attributes["viewBox"]
	if viewBox == "" {
		viewBox = attributes["viewbox"]
	}

	// The percentages are relative to the window of the picture, and the
	// library of the upstream backend cannot resolve them.
	if strings.Contains(width, "%") {
		width = ""
	}
	if strings.Contains(height, "%") {
		height = ""
	}

	// The size of the picture when the document holds both of them.
	if width != "" && height != "" {
		value, ok := numberOf(width)
		if !ok {
			return Size{}, false
		}
		other, ok := numberOf(height)
		if !ok {
			return Size{}, false
		}
		if value <= 0 || other <= 0 {
			return Size{}, false
		}
		return Size{Width: value, Height: other, Units: unitsOf(width)}, true
	}

	// The box of the view of the picture holds the size of it when the
	// document does not.
	parts := strings.FieldsFunc(viewBox, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == ','
	})
	if len(parts) < 4 {
		return Size{}, false
	}

	boxWidth, ok := numberOf(parts[2])
	if !ok {
		return Size{}, false
	}
	boxHeight, ok := numberOf(parts[3])
	if !ok {
		return Size{}, false
	}
	if boxWidth <= 0 || boxHeight <= 0 {
		return Size{}, false
	}
	if unitsOf(parts[2]) != unitsOf(parts[3]) {
		return Size{}, false
	}

	ratio := float64(boxWidth) / float64(boxHeight)

	switch {
	case width != "":
		value, ok := numberOf(width)
		if !ok || value <= 0 {
			return Size{}, false
		}
		return Size{Width: value, Height: int(float64(value) / ratio), Units: unitsOf(width)}, true
	case height != "":
		value, ok := numberOf(height)
		if !ok || value <= 0 {
			return Size{}, false
		}
		return Size{Width: int(float64(value) * ratio), Height: value, Units: unitsOf(height)}, true
	}

	return Size{Width: boxWidth, Height: boxHeight, Units: unitsOf(parts[2])}, true
}

// The shape of the number at the beginning of a text.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which reads the number at the beginning of the text and
// which lets the rest of it go.
var svgNumber = regexp.MustCompile(`^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?`)

// numberOf returns the number that the text begins with.
func numberOf(text string) (int, bool) {
	match := svgNumber.FindString(text)
	if match == "" {
		return 0, false
	}

	value, err := strconv.ParseFloat(match, 64)
	if err != nil {
		return 0, false
	}

	return int(value), true
}

// unitsOf returns the units of the size that the text holds.
//
// The rules are the ones of the library of the sizes of the pictures of the
// upstream backend, which looks at the end of the text of the size, and which
// names the units of the pixels when it knows no other units.
func unitsOf(text string) string {
	if len(text) < 2 {
		return UnitsPixel
	}
	if svgUnits.MatchString(text[len(text)-2:]) {
		return text[len(text)-2:]
	}
	return UnitsPixel
}
