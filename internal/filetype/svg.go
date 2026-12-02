/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package filetype

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// The space of the names of the files of the pictures of the SVG.
const svgNamespace = "http://www.w3.org/2000/svg"

// IsSVG reports whether the contents hold a picture of the SVG.
//
// The rules are the ones of the library of the SVG of the upstream backend,
// which reads the contents as a document of the XML and looks at the name of
// the element at the root of it. The element at the root of it must be the
// element of the SVG, and the document must be whole.
func IsSVG(contents []byte) bool {
	text := strings.TrimSpace(string(contents))
	if text == "" {
		return false
	}

	decoder := xml.NewDecoder(strings.NewReader(text))
	// The library of the SVG of the upstream backend lets the names of the
	// entities that it does not know pass, and the port lets the names of the
	// entities of the pages of the web pass.
	decoder.Entity = xml.HTMLEntity

	found := false
	first := true

	for {
		token, err := decoder.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			// The document of the contents is not whole.
			return false
		}

		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}

		if !first {
			continue
		}
		first = false

		if start.Name.Space == svgNamespace {
			found = true
			continue
		}
		if start.Name.Space == "" && strings.EqualFold(start.Name.Local, "svg") {
			found = true
			continue
		}

		// The element at the root of the document is another one.
		return false
	}

	return found
}
