/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package blog

import (
	"html"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
)

// The tags that the body of an article may hold.
//
// The editor of the client writes a small set of the tags of the web, and the
// reader of an article draws them. A tag outside of the set is thrown away,
// and the text of it stays, so a paste that carries a table or a link of an
// editor of another instance keeps the words rather than the markup.
var blogTags = map[string]bool{
	"a": true, "b": true, "blockquote": true, "br": true, "code": true,
	"del": true, "em": true, "h1": true, "h2": true, "h3": true,
	"h4": true, "h5": true, "h6": true, "hr": true, "i": true,
	"img": true, "li": true, "mark": true, "ol": true, "p": true,
	"pre": true, "s": true, "strong": true, "sub": true, "sup": true,
	"u": true, "ul": true,
}

// The tags whose text goes away with them.
//
// The text of one of these tags is code rather than prose, and keeping it
// would put the code of a page into the article.
var blogNonTextTags = map[string]bool{
	"iframe": true, "math": true, "noembed": true, "noframes": true,
	"noscript": true, "object": true, "script": true, "style": true,
	"svg": true, "template": true, "textarea": true,
}

// The attributes that each tag may hold.
var blogAttributes = map[string]map[string]bool{
	"a":    {"href": true, "title": true},
	"img":  {"alt": true, "height": true, "src": true, "title": true, "width": true},
	"code": {"class": true},
}

// sanitizeHTML removes the markup that the body of an article may not hold.
//
// The rule is an allowlist: a tag that is not named stays out of the answer
// with its text, a tag that is named keeps the text and the attributes that
// are named for it, and an address is kept only when a browser may follow it.
// The rule is applied on the way into the database, so a reader never sees a
// body that the rule did not pass.
func sanitizeHTML(input string) string {
	var out strings.Builder

	// The dangerous tags that are open at the moment.
	var skipping []string

	tokenizer := xhtml.NewTokenizer(strings.NewReader(input))

	for {
		switch tokenizer.Next() {
		case xhtml.ErrorToken:
			return out.String()

		case xhtml.TextToken:
			if len(skipping) == 0 {
				out.WriteString(html.EscapeString(string(tokenizer.Text())))
			}

		case xhtml.StartTagToken:
			name, hasAttribute := tokenizer.TagName()
			tag := strings.ToLower(string(name))

			if len(skipping) > 0 {
				if blogNonTextTags[tag] {
					skipping = append(skipping, tag)
				}
				continue
			}

			if blogNonTextTags[tag] {
				skipping = append(skipping, tag)
				continue
			}

			if !blogTags[tag] {
				continue
			}

			if tag == "a" || tag == "img" {
				writeBlogTag(&out, tag, tokenizer, hasAttribute)
				continue
			}

			out.WriteString("<" + tag)
			writeBlogAttributes(&out, tag, tokenizer, hasAttribute)
			out.WriteString(">")

		case xhtml.SelfClosingTagToken:
			name, hasAttribute := tokenizer.TagName()
			tag := strings.ToLower(string(name))

			if len(skipping) > 0 || !blogTags[tag] {
				continue
			}

			if tag == "a" || tag == "img" {
				writeBlogTag(&out, tag, tokenizer, hasAttribute)
				continue
			}

			out.WriteString("<" + tag)
			writeBlogAttributes(&out, tag, tokenizer, hasAttribute)
			out.WriteString(">")

		case xhtml.EndTagToken:
			name, _ := tokenizer.TagName()
			tag := strings.ToLower(string(name))

			if len(skipping) > 0 {
				if tag == skipping[len(skipping)-1] {
					skipping = skipping[:len(skipping)-1]
				}
				continue
			}

			if !blogTags[tag] {
				continue
			}

			out.WriteString("</" + tag + ">")
		}
	}
}

// writeBlogTag writes a link or a picture with the attributes the reader
// needs and the rules the reader should not have to trust the writer for.
func writeBlogTag(out *strings.Builder, tag string, tokenizer *xhtml.Tokenizer, hasAttribute bool) {
	href := ""
	src := ""

	out.WriteString("<" + tag)

	for hasAttribute {
		var key, value []byte
		key, value, hasAttribute = tokenizer.TagAttr()

		name := strings.ToLower(string(key))
		if !blogAttributes[tag][name] {
			continue
		}

		text := string(value)
		switch name {
		case "href":
			if !allowedBlogAddress(text, true) {
				continue
			}
			href = text
		case "src":
			if !allowedBlogAddress(text, false) {
				continue
			}
			src = text
		case "width", "height":
			if !numericAttribute(text) {
				continue
			}
		case "class":
			// A code block names the language of its text. The name reaches
			// the sheet of the reader, so it is a name and not a document.
			if tag != "code" || !blogLanguageClass.MatchString(text) {
				continue
			}
		}

		out.WriteString(" " + name + `="` + html.EscapeString(text) + `"`)
	}

	if tag == "a" {
		// A link that was written by an author leaves the page that holds the
		// article. The rel names the link as one that a reader follows, and
		// the window of the instance keeps its opener.
		if href != "" {
			out.WriteString(` target="_blank" rel="noopener noreferrer nofollow ugc"`)
		}
	}
	if tag == "img" && src == "" {
		// A picture without an address would ask the reader for one. The tag
		// is written as an empty closing pair, so the text around it stays
		// in place.
		out.WriteString("/>")
		return
	}
	out.WriteString(">")
}

// writeBlogAttributes writes the attributes of a tag other than a link or a
// picture. Only the code class is allowed among them.
func writeBlogAttributes(out *strings.Builder, tag string, tokenizer *xhtml.Tokenizer, hasAttribute bool) {
	for hasAttribute {
		var key, value []byte
		key, value, hasAttribute = tokenizer.TagAttr()

		name := strings.ToLower(string(key))
		if !blogAttributes[tag][name] {
			continue
		}
		text := string(value)
		if name == "class" && (tag != "code" || !blogLanguageClass.MatchString(text)) {
			continue
		}
		out.WriteString(" " + name + `="` + html.EscapeString(text) + `"`)
	}
}

// Allowed schemes of a link. A picture of an article is fetched by the
// browser, so only the schemes of the web may name one.
var blogLinkSchemes = map[string]bool{
	"http": true, "https": true, "mailto": true,
}

var blogImageSchemes = map[string]bool{
	"http": true, "https": true,
}

// The shape of the class of a code block. The name of a language is written
// by the editor and read by the sheet of the reader; a text with other marks
// is not a name of a language.
var blogLanguageClass = regexp.MustCompile(`^language-[A-Za-z0-9_+#.-]{1,32}$`)

// allowedBlogAddress reports whether a browser may follow an address.
//
// The browser drops the control characters of an address before it reads its
// scheme, so the check does the same: a text of `java\nscript:` is the script
// scheme to the browser, and it is the script scheme here as well.
func allowedBlogAddress(raw string, link bool) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}

	// The browser treats a backslash as a slash in an address of the web, so
	// a check that kept it as a character of a path would read the address
	// differently from the browser.
	cleaned := make([]rune, 0, len(trimmed))
	for _, r := range trimmed {
		if r <= ' ' || r == 0x7f {
			continue
		}
		if r == '\\' {
			r = '/'
		}
		cleaned = append(cleaned, r)
	}
	text := string(cleaned)

	if strings.HasPrefix(text, "//") {
		return true
	}

	colon := strings.IndexRune(text, ':')
	if colon < 0 {
		// An address without a scheme is a path of the instance or of the
		// page that holds the article.
		return true
	}

	// A colon after the first separator belongs to the path.
	for _, separator := range []string{"/", "?", "#"} {
		if index := strings.Index(text, separator); index >= 0 && index < colon {
			return true
		}
	}

	scheme := strings.ToLower(text[:colon])
	if link {
		return blogLinkSchemes[scheme]
	}
	return blogImageSchemes[scheme]
}

// numericAttribute reports whether an attribute holds a number of pixels.
func numericAttribute(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 6 {
		return false
	}
	for _, r := range value {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// textOfHTML answers the words of a body, with a space between the words of
// two blocks.
func textOfHTML(input string) string {
	var out strings.Builder
	skipping := 0

	tokenizer := xhtml.NewTokenizer(strings.NewReader(input))
	for {
		switch tokenizer.Next() {
		case xhtml.ErrorToken:
			return collapseSpaces(out.String())
		case xhtml.TextToken:
			if skipping == 0 {
				out.WriteString(string(tokenizer.Text()))
				out.WriteByte(' ')
			}
		case xhtml.StartTagToken:
			name, _ := tokenizer.TagName()
			if blogNonTextTags[strings.ToLower(string(name))] {
				skipping++
			}
		case xhtml.EndTagToken:
			name, _ := tokenizer.TagName()
			if blogNonTextTags[strings.ToLower(string(name))] && skipping > 0 {
				skipping--
			}
		}
	}
}

// collapseSpaces answers the text with one space between the words.
func collapseSpaces(input string) string {
	return strings.Join(strings.Fields(input), " ")
}

// readingMinutesOf estimates the minutes a reader spends on a body.
//
// A reader of Chinese and Japanese reads characters, and a reader of the
// Latin scripts reads words, so the estimate counts both. The numbers are the
// usual ones of a comfortable reading pace and are a hint, not a rule: the
// reader of the article decides how long it takes.
func readingMinutesOf(body string) int {
	text := textOfHTML(body)
	if text == "" {
		return 1
	}

	var characters, words int
	inWord := false
	for _, r := range text {
		if isCJK(r) {
			characters++
			inWord = false
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if !inWord {
				words++
				inWord = true
			}
			continue
		}
		inWord = false
	}

	minutes := (characters+399)/400 + (words+199)/200
	if minutes < 1 {
		return 1
	}
	return minutes
}

// isCJK reports whether the rune is a character of a script that a reader
// reads one at a time.
func isCJK(r rune) bool {
	switch {
	case r >= 0x2e80 && r <= 0x9fff: // radicals, kana, unified ideographs
		return true
	case r >= 0xa960 && r <= 0xa97f: // Hangul Jamo Extended-A
		return true
	case r >= 0xac00 && r <= 0xd7af: // Hangul syllables
		return true
	case r >= 0xf900 && r <= 0xfaff: // compatibility ideographs
		return true
	case r >= 0xff66 && r <= 0xff9f: // halfwidth kana
		return true
	case r >= 0x20000 && r <= 0x3ffff: // supplementary ideographs
		return true
	}
	return false
}

// summaryOf answers a short text of the body for a card that the author left
// without a summary.
func summaryOf(body string) string {
	const limit = 200

	text := textOfHTML(body)
	if text == "" {
		return ""
	}

	var out strings.Builder
	count := 0
	for _, r := range text {
		if count >= limit {
			break
		}
		out.WriteRune(r)
		count++
	}
	if utf8.RuneCountInString(text) > limit {
		out.WriteString("…")
	}
	return out.String()
}
