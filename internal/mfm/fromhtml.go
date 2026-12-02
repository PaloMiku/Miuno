/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// The conversion of the HTML of the notes of the other instances into the
// markup of Misskey.
//
// The upstream backend turns the HTML of a note with the `fromHtml` of the
// service `MfmService`, which walks the tree of the document and writes the
// markup for every element of it. The port walks the same tree with the parser
// of the standard library of the language.
//
// Source: packages/backend/src/core/MfmService.ts (fromHtml)
package mfm

import (
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// The shapes of the addresses of a page that the conversion treats on its own,
// the way the upstream implementation holds them as constants of it.
//
// Source: packages/backend/src/core/MfmService.ts
var (
	// urlRegexp matches an address of a page that continues a text, and
	// urlRegexpFull matches one that ends the text.
	urlRegexp     = regexp.MustCompile(`^https?:\/\/[\w\/:%#@$&?!()\[\]~.,=+\-]+`)
	urlRegexpFull = regexp.MustCompile(`^https?:\/\/[\w\/:%#@$&?!()\[\]~.,=+\-]+$`)

	// brNewlinePattern matches a break of the line that carries a newline
	// behind it. Some of the instances of the other networks write both, and
	// the markup of Misskey holds one of them.
	brNewlinePattern = regexp.MustCompile(`(?i)<br\s?/?>\r?\n`)

	// rubyNGPattern matches the text that turns the reading of a word into a
	// normal text: a space or a mark of the markup of Misskey in it.
	//
	// Source: packages/backend/src/core/MfmService.ts (fromHtml)
	rubyNGPattern = regexp.MustCompile(`[\s\[\]\v\p{Zs}\x{2028}\x{2029}\x{feff}]`)
)

// FromHTML turns the HTML of a note into the markup of Misskey.
//
// The names of the topics are the names the document of the note carries for
// them, marks of the topics included. The upstream backend normalises them
// before it compares the text of a link of the document with one of them, so
// that a topic that another instance wrote in full width letters is read as
// the topic the note names.
//
// Source: packages/backend/src/core/MfmService.ts (fromHtml)
func FromHTML(h string, hashtagNames []string) string {
	// some AP servers like Pixelfed use br tags as well as newlines
	h = brNewlinePattern.ReplaceAllString(h, "\n")

	normalized := map[string]bool{}
	for _, name := range hashtagNames {
		normalized[NormalizeTag(name)] = true
	}

	// The parser of the standard library reads a whole document, so the
	// fragment of the note is wrapped into a div and read out of the body of
	// it, the way the upstream implementation wraps the fragment into one.
	root, err := html.Parse(strings.NewReader("<div>" + h + "</div>"))
	if err != nil {
		return h
	}

	var text strings.Builder
	body := elementOf(root, "body")
	if body != nil {
		for child := body.FirstChild; child != nil; child = child.NextSibling {
			analyzeHTMLNode(&text, child, normalized)
		}
	}

	return strings.TrimSpace(text.String())
}

// analyzeHTMLNode writes the markup of one node of the document into the text.
//
// The rules are the ones of the `analyze` of the upstream implementation.
//
// Source: packages/backend/src/core/MfmService.ts (fromHtml)
func analyzeHTMLNode(text *strings.Builder, node *html.Node, hashtags map[string]bool) {
	if node.Type == html.TextNode {
		text.WriteString(node.Data)
		return
	}

	// Skip comment or document type node.
	if node.Type != html.ElementNode {
		return
	}

	switch strings.ToUpper(node.Data) {
	case "BR":
		text.WriteString("\n")

	case "A":
		analyzeAnchor(text, node, hashtags)

	case "H1":
		text.WriteString("【")
		analyzeHTMLChildren(text, node, hashtags)
		text.WriteString("】\n")

	case "B", "STRONG":
		text.WriteString("**")
		analyzeHTMLChildren(text, node, hashtags)
		text.WriteString("**")

	case "SMALL":
		text.WriteString("<small>")
		analyzeHTMLChildren(text, node, hashtags)
		text.WriteString("</small>")

	case "S", "DEL":
		text.WriteString("~~")
		analyzeHTMLChildren(text, node, hashtags)
		text.WriteString("~~")

	case "I", "EM":
		text.WriteString("<i>")
		analyzeHTMLChildren(text, node, hashtags)
		text.WriteString("</i>")

	case "RUBY":
		analyzeRuby(text, node, hashtags)

	// block code (<pre><code>)
	case "PRE":
		analyzePre(text, node, hashtags)

	// inline code (<code>)
	case "CODE":
		text.WriteString("`")
		analyzeHTMLChildren(text, node, hashtags)
		text.WriteString("`")

	case "BLOCKQUOTE":
		if t := textOfHTMLNode(node); t != "" {
			text.WriteString("\n> ")
			text.WriteString(strings.ReplaceAll(t, "\n", "\n> "))
		}

	case "P", "H2", "H3", "H4", "H5", "H6":
		text.WriteString("\n\n")
		analyzeHTMLChildren(text, node, hashtags)

	// other block elements
	case "DIV", "HEADER", "FOOTER", "ARTICLE", "LI", "DT", "DD":
		text.WriteString("\n")
		analyzeHTMLChildren(text, node, hashtags)

	default: // includes inline elements
		analyzeHTMLChildren(text, node, hashtags)
	}
}

// analyzeHTMLChildren writes the markup of the children of a node into the
// text.
func analyzeHTMLChildren(text *strings.Builder, node *html.Node, hashtags map[string]bool) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		analyzeHTMLNode(text, child, hashtags)
	}
}

// analyzeAnchor writes the markup of a link of the document into the text.
//
// The upstream backend reads a link of the document as a topic, as a mention
// or as a link of the markup of Misskey, in that order.
//
// Source: packages/backend/src/core/MfmService.ts (fromHtml)
func analyzeAnchor(text *strings.Builder, node *html.Node, hashtags map[string]bool) {
	txt := textOfHTMLNode(node)
	rel := attributeOf(node, "rel")
	href := attributeOf(node, "href")

	// ハッシュタグ
	if len(hashtags) > 0 && href != "" && hashtags[NormalizeTag(txt)] {
		text.WriteString(txt)
		return
	}

	// メンション
	if strings.HasPrefix(txt, "@") && !strings.HasPrefix(rel, "me ") {
		parts := strings.Split(txt, "@")
		switch {
		case len(parts) == 2 && href != "":
			// ホスト名部分が省略されているので復元する
			//
			// The upstream backend throws when the address of the link is not
			// the address of a page, and the whole note is lost with it. The
			// port keeps the text of the mention instead, so that a broken
			// address of the other instance does not lose the note.
			if host := hostnameOf(href); host != "" {
				text.WriteString(txt + "@" + host)
			} else {
				text.WriteString(txt)
			}
		case len(parts) == 3:
			text.WriteString(txt)
		}
		return
	}

	// その他
	text.WriteString(generateLinkMarkup(txt, href))
}

// generateLinkMarkup writes the markup of a link the way the upstream
// implementation does.
//
// Source: packages/backend/src/core/MfmService.ts (fromHtml)
func generateLinkMarkup(txt, href string) string {
	if href == "" && txt == "" {
		return ""
	}
	if href == "" {
		return txt
	}
	if txt == "" || txt == href { // #6383: Missing text node
		if urlRegexpFull.MatchString(href) {
			return href
		}
		return "<" + href + ">"
	}
	if urlRegexp.MatchString(href) && !urlRegexpFull.MatchString(href) { // #6846
		return "[" + txt + "](<" + href + ">)"
	}
	return "[" + txt + "](" + href + ")"
}

// analyzeRuby writes the markup of the reading of a word into the text.
//
// The reading is written as the call of the function `ruby` of the markup, and
// a reading that holds a space or a mark of the markup turns the whole element
// into a normal text, the way the upstream implementation reads it.
//
// Source: packages/backend/src/core/MfmService.ts (fromHtml)
func analyzeRuby(text *strings.Builder, node *html.Node, hashtags map[string]bool) {
	type rubyPair struct{ base, rt string }

	var ruby []rubyPair
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.TextNode {
			if !rubyNGPattern.MatchString(child.Data) {
				ruby = append(ruby, rubyPair{base: child.Data})
			}
			continue
		}
		if child.Type != html.ElementNode {
			continue
		}

		switch strings.ToUpper(child.Data) {
		case "RP":
			continue

		case "RT":
			if len(ruby) == 0 {
				// A reading before a base is an element the markup of Misskey
				// holds no place for, and the element is a normal text.
				analyzeHTMLChildren(text, node, hashtags)
				return
			}
			rt := textOfHTMLNode(child)
			if rubyNGPattern.MatchString(rt) {
				// If any space is included in rt, it is treated as a normal
				// text.
				analyzeHTMLChildren(text, node, hashtags)
				return
			}
			ruby[len(ruby)-1].rt = rt

		default:
			// If any other element is included in ruby, it is treated as a
			// normal text.
			analyzeHTMLChildren(text, node, hashtags)
			return
		}
	}

	for _, pair := range ruby {
		text.WriteString("$[ruby " + pair.base + " " + pair.rt + "]")
	}
}

// analyzePre writes the markup of the code of a block into the text.
//
// The upstream backend reads a block of the code as the fence of the markup,
// and it reads the code that an instance of the other network escaped as the
// code of the block as well.
//
// Source: packages/backend/src/core/MfmService.ts (fromHtml)
func analyzePre(text *strings.Builder, node *html.Node, hashtags map[string]bool) {
	children := childrenOf(node)
	if len(children) == 1 && children[0].Type == html.ElementNode && strings.EqualFold(children[0].Data, "CODE") {
		text.WriteString("\n```\n")
		text.WriteString(textOfHTMLNode(children[0]))
		text.WriteString("\n```\n")
		return
	}
	if len(children) == 1 && children[0].Type == html.TextNode {
		raw := children[0].Data
		if strings.HasPrefix(raw, "<code>") && strings.HasSuffix(raw, "</code>") {
			text.WriteString("\n```\n")
			text.WriteString(raw[6 : len(raw)-7])
			text.WriteString("\n```\n")
			return
		}
	}
	analyzeHTMLChildren(text, node, hashtags)
}

// textOfHTMLNode reads the text of a node, without the markup of it.
//
// The upstream implementation reads the text of a break of the line as the
// newline of it, and the text of every other element as the text of the
// children of it.
//
// Source: packages/backend/src/core/MfmService.ts (fromHtml)
func textOfHTMLNode(node *html.Node) string {
	if node.Type == html.TextNode {
		return node.Data
	}
	if node.Type != html.ElementNode {
		return ""
	}
	if strings.EqualFold(node.Data, "BR") {
		return "\n"
	}

	var out strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		out.WriteString(textOfHTMLNode(child))
	}
	return out.String()
}

// attributeOf reads the value of an attribute of a node, and nothing when the
// node holds no such attribute.
func attributeOf(node *html.Node, name string) string {
	for _, attr := range node.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}
	return ""
}

// childrenOf returns the children of a node as a list of them.
func childrenOf(node *html.Node) []*html.Node {
	var out []*html.Node
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		out = append(out, child)
	}
	return out
}

// elementOf returns the first element of the document that the name names.
func elementOf(node *html.Node, name string) *html.Node {
	if node == nil {
		return nil
	}
	if node.Type == html.ElementNode && strings.EqualFold(node.Data, name) {
		return node
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if found := elementOf(child, name); found != nil {
			return found
		}
	}
	return nil
}

// hostnameOf reads the name of the host of an address of a page, the way the
// hostname of the class `URL` of the runtime of Node reads it: without the
// scheme, the account and the port, and in the lower case.
func hostnameOf(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Hostname())
}
