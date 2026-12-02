/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package rss

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// element is one element of the document of a feed.
//
// The order of the text, of the attributes and of the children is the order of
// the document, because the builder of the xml2js of the upstream backend writes
// the markup of an element in that order.
type element struct {
	// name is the name of the element, with the prefix of its namespace.
	name string
	// text is the text of the element.
	text string
	// hasText tells that the text of the element is not only spaces.
	hasText bool
	// cdata tells that a part of the text of the element came of a section of
	// the characters of a document.
	cdata bool
	// attrs holds the attributes of the element, in the order of the document.
	attrs []attribute
	// children holds the children of the element, in the order of the document.
	children []*element
}

// attribute is one attribute of an element.
type attribute struct {
	// name is the name of the attribute, with the prefix of its namespace.
	name string
	// value is the value of the attribute.
	value string
}

// child returns the children of the element that hold the name.
func (e *element) child(name string) []*element {
	var out []*element
	for _, child := range e.children {
		if child.name == name {
			out = append(out, child)
		}
	}
	return out
}

// attribute returns the value of an attribute of the element.
func (e *element) attribute(name string) (string, bool) {
	for _, attr := range e.attrs {
		if attr.name == name {
			return attr.value, true
		}
	}
	return "", false
}

// attributes returns the attributes of the element.
func (e *element) attributes() (map[string]string, bool) {
	if len(e.attrs) == 0 {
		return nil, false
	}
	out := make(map[string]string, len(e.attrs))
	for _, attr := range e.attrs {
		out[attr.name] = attr.value
	}
	return out, true
}

// shape returns the shape of the element.
//
// The shape is the one of the xml2js of the upstream backend: the text of an
// element that holds nothing else is the text itself, and the text, the
// attributes and the children of the other ones are held by the keys "_", "$"
// and the name of the children.
func (e *element) shape() any {
	if len(e.attrs) == 0 && len(e.children) == 0 {
		return e.text
	}

	out := map[string]any{}
	if e.hasText {
		out["_"] = e.text
	}
	if len(e.attrs) > 0 {
		attributes := make(map[string]string, len(e.attrs))
		for _, attr := range e.attrs {
			attributes[attr.name] = attr.value
		}
		out["$"] = attributes
	}
	for _, child := range e.children {
		list, _ := out[child.name].([]any)
		out[child.name] = append(list, child.shape())
	}

	return out
}

// markup renders the markup of the element under the name.
//
// The rules are the ones of the builder of the xml2js of the upstream backend:
// the attributes come first, the text comes before the children, and an element
// that holds neither text nor children ends itself.
func (e *element) markup(name string) string {
	var b strings.Builder
	b.WriteString("<" + name)

	for _, attr := range e.attrs {
		b.WriteString(" " + attr.name + "=\"" + escapeAttribute(attr.value) + "\"")
	}

	text := e.text
	if text == "" {
		text = ""
	}

	if text == "" && len(e.children) == 0 {
		b.WriteString("/>")
		return b.String()
	}

	b.WriteString(">")
	if text != "" {
		b.WriteString(escapeText(text))
	}
	for _, child := range e.children {
		b.WriteString(child.markup(child.name))
	}
	b.WriteString("</" + name + ">")

	return b.String()
}

// parseDocument reads the document of a feed.
//
// The shape of the document is the one of the xml2js of the rss-parser of the
// upstream backend: the text of an element is held by the key "_", its
// attributes by the key "$", and its children by the name of theirs.
func parseDocument(content []byte) (*element, error) {
	decoder := xml.NewDecoder(bytes.NewReader(content))
	decoder.Strict = false
	decoder.Entity = xml.HTMLEntity

	var root *element
	for {
		token, err := decoder.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("rss: read the document: %w", err)
		}

		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if root != nil {
			return nil, fmt.Errorf("rss: the document holds more than one root")
		}

		child, err := parseElement(decoder, content, start)
		if err != nil {
			return nil, err
		}
		root = child
	}

	if root == nil {
		return nil, fmt.Errorf("rss: the document holds no root")
	}

	return root, nil
}

// parseElement reads an element and its children.
//
// The answer holds the text of the element when it holds nothing else, which is
// the shape of the xml2js of the rss-parser of the upstream backend.
func parseElement(decoder *xml.Decoder, content []byte, start xml.StartElement) (*element, error) {
	out := &element{name: elementName(start.Name)}

	for _, attr := range start.Attr {
		out.attrs = append(out.attrs, attribute{
			name:  attributeName(attr.Name),
			value: attr.Value,
		})
	}

	var text strings.Builder
	for {
		before := decoder.InputOffset()
		token, err := decoder.RawToken()
		if err != nil {
			return nil, fmt.Errorf("rss: read the document: %w", err)
		}

		switch t := token.(type) {
		case xml.StartElement:
			child, err := parseElement(decoder, content, t)
			if err != nil {
				return nil, err
			}
			out.children = append(out.children, child)
		case xml.CharData:
			text.Write(t)
			if isCDATA(content, before, decoder.InputOffset()) {
				out.cdata = true
			}
		case xml.EndElement:
			out.text = text.String()
			out.hasText = strings.TrimSpace(out.text) != "" || out.cdata
			return out, nil
		}
	}
}

// isCDATA tells that the text that the document holds between the two places
// came of a section of the characters of a document.
//
// The runtime of the upstream backend keeps the text of such a section even
// when it holds nothing else than spaces.
func isCDATA(content []byte, before, after int64) bool {
	if before < 0 || after > int64(len(content)) || before >= after {
		return false
	}
	return bytes.HasPrefix(content[before:after], []byte("<![CDATA["))
}

// elementName returns the name of an element.
//
// The name holds the prefix of the namespace of the element, because the
// upstream backend looks at the elements of the namespaces of the podcasts and
// of the news.
func elementName(name xml.Name) string {
	if name.Space == "" {
		return name.Local
	}
	return name.Space + ":" + name.Local
}

// attributeName returns the name of an attribute.
//
// The name holds the prefix of the namespace of the attribute, because the
// upstream backend looks at the declaration of the namespace of the podcasts.
func attributeName(name xml.Name) string {
	if name.Space == "" {
		return name.Local
	}
	return name.Space + ":" + name.Local
}

// escapeText escapes the characters of a text that the markup holds a meaning
// in.
//
// The rules are the ones of the textEscape of the xmlbuilder of the upstream
// backend.
func escapeText(text string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		"\r", "&#xD;",
	)
	return replacer.Replace(text)
}

// escapeAttribute escapes the characters of a value of an attribute.
//
// The rules are the ones of the attEscape of the xmlbuilder of the upstream
// backend.
func escapeAttribute(text string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		"\"", "&quot;",
		"\t", "&#x9;",
		"\n", "&#xA;",
		"\r", "&#xD;",
	)
	return replacer.Replace(text)
}
