/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package urlpreview

import (
	"strings"

	"golang.org/x/net/html"
)

// attrMatch is a pair of a name of an attribute and of the value of it.
type attrMatch struct {
	name  string
	value string
}

// attr builds a pair of a name of an attribute and of the value of it.
func attr(name, value string) attrMatch {
	return attrMatch{name: name, value: value}
}

// selector picks the elements of a document.
//
// The upstream library picks the elements with the selectors of the language of
// the scripts. The port needs a few of them only, and it holds them as the
// name of a tag and as the attributes that the element must have.
type selector struct {
	tag   string
	id    string
	attrs []attrMatch
}

// tagSelector builds a selector of the elements of a tag.
func tagSelector(name string, attrs ...attrMatch) selector {
	return selector{tag: name, attrs: attrs}
}

// idSelector builds a selector of the element of an identifier.
func idSelector(name string) selector {
	return selector{id: name}
}

// matches reports whether the element is one of the ones the selector picks.
func (s selector) matches(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	if s.tag != "" && !strings.EqualFold(n.Data, s.tag) {
		return false
	}
	if s.id != "" {
		value, ok := attribute(n, "id")
		if !ok || value != s.id {
			return false
		}
	}

	for _, a := range s.attrs {
		value, ok := attribute(n, a.name)
		if !ok {
			return false
		}
		if !attributeValueEqual(a.name, value, a.value) {
			return false
		}
	}
	return true
}

// attributeValueEqual compares the value of an attribute.
//
// The library of the language of the scripts compares the values of the
// attributes that the standard of the web knows in a way that does not care
// about the case of them, and the other ones with the case of them.
//
// The list is the list of the attributes of the standard of the web, and the
// library of the selectors of the upstream project holds the same one.
func attributeValueEqual(name, value, want string) bool {
	if caseInsensitiveAttributes[name] {
		return strings.EqualFold(value, want)
	}
	return value == want
}

// caseInsensitiveAttributes holds the attributes whose values the standard of
// the web knows without the case of them.
var caseInsensitiveAttributes = map[string]bool{
	"accept":         true,
	"accept-charset": true,
	"align":          true,
	"alink":          true,
	"axis":           true,
	"bgcolor":        true,
	"charset":        true,
	"checked":        true,
	"clear":          true,
	"codetype":       true,
	"color":          true,
	"compact":        true,
	"declare":        true,
	"defer":          true,
	"dir":            true,
	"direction":      true,
	"disabled":       true,
	"enctype":        true,
	"face":           true,
	"frame":          true,
	"hreflang":       true,
	"http-equiv":     true,
	"lang":           true,
	"language":       true,
	"link":           true,
	"media":          true,
	"method":         true,
	"multiple":       true,
	"nohref":         true,
	"noresize":       true,
	"noshade":        true,
	"nowrap":         true,
	"readonly":       true,
	"rel":            true,
	"rev":            true,
	"rules":          true,
	"scope":          true,
	"scrolling":      true,
	"selected":       true,
	"shape":          true,
	"target":         true,
	"text":           true,
	"type":           true,
	"valign":         true,
	"valuetype":      true,
	"vlink":          true,
}

// attribute reads the value of an attribute of an element.
//
// The names of the attributes of a page are not of the case of them, so the
// port reads them without the case of them as well.
func attribute(n *html.Node, name string) (string, bool) {
	if n == nil {
		return "", false
	}
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, name) {
			return a.Val, true
		}
	}
	return "", false
}

// attributeOf reads the value of an attribute of an element, and it answers
// the empty text when the element has no such attribute.
//
// The upstream library answers nothing when the attribute is missing, and the
// empty text is the same for the uses of it, because the language of the
// scripts holds the empty text to be false.
func attributeOf(n *html.Node, name string) string {
	value, _ := attribute(n, name)
	return value
}

// document is a page of the web.
type document struct {
	root *html.Node
}

// parseDocument reads a page of the web.
func parseDocument(body string) *document {
	root, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return &document{}
	}
	return &document{root: root}
}

// find returns the first element of the document that the selector picks.
//
// The upstream library picks the first element of the order of the document as
// well.
func (d *document) find(s selector) *html.Node {
	if d == nil || d.root == nil {
		return nil
	}

	var found *html.Node
	walk(d.root, func(n *html.Node) bool {
		if s.matches(n) {
			found = n
			return false
		}
		return true
	})
	return found
}

// findAll returns every element of the document that the selector picks.
func (d *document) findAll(s selector) []*html.Node {
	if d == nil || d.root == nil {
		return nil
	}

	var found []*html.Node
	walk(d.root, func(n *html.Node) bool {
		if s.matches(n) {
			found = append(found, n)
		}
		return true
	})
	return found
}

// contentOf reads the content of the first element that the selector picks.
func (d *document) contentOf(s selector) string {
	return attributeOf(d.find(s), "content")
}

// walk visits every element of a document, in the order of the document.
//
// The visit stops when the visitor asks it to.
func walk(root *html.Node, visit func(*html.Node) bool) {
	var rec func(*html.Node) bool
	rec = func(n *html.Node) bool {
		if n.Type == html.ElementNode && !visit(n) {
			return false
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if !rec(c) {
				return false
			}
		}
		return true
	}
	rec(root)
}

// text reads the text of an element and of the elements under it.
func text(n *html.Node) string {
	if n == nil {
		return ""
	}

	var b strings.Builder
	var rec func(*html.Node)
	rec = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			rec(c)
		}
	}
	rec(n)
	return b.String()
}
