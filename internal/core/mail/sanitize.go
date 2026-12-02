/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package mail

import (
	"html"
	"strings"

	xhtml "golang.org/x/net/html"
)

// The tags that the body of a mail may hold.
//
// The upstream backend runs the body of a mail through the sanitize-html
// library of it, which keeps a list of the tags that it allows and throws the
// rest of them away. This port keeps a list of its own.
var allowedTags = map[string]bool{
	"a": true, "abbr": true, "b": true, "blockquote": true, "br": true,
	"code": true, "del": true, "div": true, "em": true, "h1": true,
	"h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "hr": true,
	"i": true, "img": true, "li": true, "ol": true, "p": true, "pre": true,
	"s": true, "span": true, "strong": true, "sub": true, "sup": true,
	"table": true, "tbody": true, "td": true, "th": true, "thead": true,
	"tr": true, "u": true, "ul": true,
}

// The attributes that each tag may hold.
//
// The upstream backend lets no attribute on any other tag.
var allowedAttributes = map[string]map[string]bool{
	"a":   {"href": true, "name": true, "target": true, "rel": true},
	"img": {"src": true, "alt": true, "title": true, "width": true, "height": true},
	"td":  {"colspan": true, "rowspan": true},
	"th":  {"colspan": true, "rowspan": true},
}

// The tags whose text is thrown away with them.
//
// The upstream backend keeps the text of a tag that it does not allow, except
// for these ones, which hold no text of their own.
var nonTextTags = map[string]bool{
	"script": true, "style": true, "textarea": true, "option": true,
}

// The schemes that the address of a link may hold.
//
// The upstream backend allows these ones and the addresses that hold no
// scheme at all.
var allowedSchemes = []string{"http:", "https:", "ftp:", "mailto:", "tel:"}

// sanitize removes the markup that the body of a mail may not hold.
//
// The rules are the ones of the upstream EmailService.sendEmail, which runs
// the body of a mail through the sanitize-html library of it: the tags that
// the library allows stay, the other ones are thrown away but keep their
// text, and the tags that hold no text take their text with them.
func sanitize(input string) string {
	var out strings.Builder

	// The tags that hold no text and are open at the moment.
	var open []string

	tokenizer := xhtml.NewTokenizer(strings.NewReader(input))

	for {
		switch tokenizer.Next() {
		case xhtml.ErrorToken:
			return out.String()

		case xhtml.TextToken:
			if len(open) == 0 {
				out.WriteString(html.EscapeString(string(tokenizer.Text())))
			}

		case xhtml.StartTagToken:
			name, hasAttr := tokenizer.TagName()
			tag := strings.ToLower(string(name))

			if len(open) > 0 {
				// The tokenizer is inside a tag that holds no text.
				if nonTextTags[tag] {
					open = append(open, tag)
				}
				continue
			}

			if nonTextTags[tag] {
				open = append(open, tag)
				continue
			}

			if !allowedTags[tag] {
				continue
			}

			out.WriteString("<" + tag)
			writeAttributes(&out, tag, tokenizer, hasAttr)
			out.WriteString(">")

		case xhtml.SelfClosingTagToken:
			name, hasAttr := tokenizer.TagName()
			tag := strings.ToLower(string(name))

			if len(open) > 0 || !allowedTags[tag] {
				continue
			}

			out.WriteString("<" + tag)
			writeAttributes(&out, tag, tokenizer, hasAttr)
			out.WriteString(">")

		case xhtml.EndTagToken:
			name, _ := tokenizer.TagName()
			tag := strings.ToLower(string(name))

			if len(open) > 0 {
				if tag == open[len(open)-1] {
					open = open[:len(open)-1]
				}
				continue
			}

			if !allowedTags[tag] {
				continue
			}

			out.WriteString("</" + tag + ">")
		}
	}
}

// writeAttributes writes the attributes of a tag that the instance allows.
func writeAttributes(out *strings.Builder, tag string, tokenizer *xhtml.Tokenizer, hasAttr bool) {
	for hasAttr {
		var key, value []byte
		key, value, hasAttr = tokenizer.TagAttr()

		name := strings.ToLower(string(key))
		if !allowedAttributes[tag][name] {
			continue
		}

		if (name == "href" || name == "src") && !allowedScheme(string(value)) {
			continue
		}

		out.WriteString(" " + name + `="` + html.EscapeString(string(value)) + `"`)
	}
}

// allowedScheme tells whether the address of a link may be used.
//
// The upstream backend lets the addresses that hold no scheme and the ones of
// a few schemes, and throws the others away.
func allowedScheme(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return true
	}

	// The addresses that hold no host of their own are allowed.
	if strings.HasPrefix(trimmed, "//") {
		return true
	}

	lower := strings.ToLower(trimmed)
	for _, scheme := range allowedSchemes {
		if strings.HasPrefix(lower, scheme) {
			return true
		}
	}

	return false
}
