/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package mfm

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// The kinds of the nodes of the tree of the markup.
const (
	KindText         = "text"
	KindBold         = "bold"
	KindItalic       = "italic"
	KindStrike       = "strike"
	KindSmall        = "small"
	KindCenter       = "center"
	KindPlain        = "plain"
	KindInlineCode   = "inlineCode"
	KindBlockCode    = "blockCode"
	KindMathInline   = "mathInline"
	KindMathBlock    = "mathBlock"
	KindQuote        = "quote"
	KindMention      = "mention"
	KindHashtag      = "hashtag"
	KindEmojiCode    = "emojiCode"
	KindUnicodeEmoji = "unicodeEmoji"
	KindLink         = "link"
	KindURL          = "url"
	KindFn           = "fn"
	KindSearch       = "search"
)

// Node is a node of the tree of the markup.
type Node struct {
	// Kind is the kind of the node.
	Kind string

	// Text is the text of a node of the kind `text`.
	Text string

	// Code is the code of a node of the kinds `inlineCode`, `blockCode`,
	// `mathInline` and `mathBlock`.
	Code string

	// Lang is the name of the language of a block of code.
	Lang string

	// Name is the name of a node of the kinds `hashtag`, `emojiCode` and
	// `fn`.
	Name string

	// Username is the name of the account of a mention.
	Username string

	// Host is the instance of the account of a mention.
	Host string

	// Acct is the account of a mention, with its instance.
	Acct string

	// URL is the address of a node of the kinds `link` and `url`.
	URL string

	// Query is the words that a node of the kind `search` asks the world
	// for, without the mark of the search.
	Query string

	// Content is the line that a node of the kind `search` holds, as the
	// writer wrote it, with the mark of the search.
	Content string

	// Emoji is the character of a node of the kind `unicodeEmoji`.
	Emoji string

	// Children are the nodes of a node that holds others.
	Children []Node
}

// PlainKinds are the kinds of the nodes that hold nothing of the markup of
// Misskey.
//
// The upstream backend leaves the field `_misskey_content` out of a document
// when every node of it is of one of these kinds, because the text of such a
// document holds nothing that the other instances cannot read.
//
// Source: packages/backend/src/core/activitypub/ApMfmService.ts
var PlainKinds = []string{
	KindText,
	KindUnicodeEmoji,
	KindEmojiCode,
	KindMention,
	KindHashtag,
	KindURL,
}

// IsPlain reports whether every node of a tree is of a plain kind.
func IsPlain(nodes []Node) bool {
	for _, node := range nodes {
		found := false
		for _, kind := range PlainKinds {
			if node.Kind == kind {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// nestLimit is the deepest nesting of the markup the library reads. A rule
// that would read deeper than the limit reads a character of the text
// instead, so that a text that nests the marks without an end stays a text
// and the parse of it ends.
//
// Source: packages/backend/node_modules/mfm-js (nestLimit of the state)
const nestLimit = 20

// parser holds the state of a parse.
type parser struct {
	// input is the text the parser reads.
	input string

	// pos is the place of the parser in the text, in bytes.
	pos int

	// linkLabel tells that the parser reads the label of a link, where the
	// library reads no mention, no hashtag, no address and no link of its
	// own.
	linkLabel bool

	// linkFailures holds, for every text, the places where a link failed to
	// close at a depth of the nesting, so that the parser does not read the
	// same failing link again at every character of a long label. The map is
	// shared with the parser of the content of a quote, the way the library
	// shares the state of the parse with it.
	//
	// Source: packages/backend/node_modules/mfm-js (getLinkLabelFailures)
	linkFailures map[string]map[int]map[int]bool
}

// Parse reads the markup of a note into a tree of nodes.
//
// The rules of the parser are the ones of the library `mfm-js` 0.27.0, which
// is the library the upstream backend reads the markup of a note with, and
// the test of the package holds the parser against the corpus of the tests
// of the library itself.
func Parse(input string) []Node {
	p := &parser{input: input, linkFailures: map[string]map[int]map[int]bool{}}
	return mergeText(p.parseFullContent(0))
}

// ParseSimple reads the markup of a field of an account, such as the name
// of it or a field of the profile of it, with the rules the upstream
// backend reads such fields with: the emoji of the instance, the emoji of
// the Unicode and the plain tags, and no markup beside them.
//
// The upstream backend reads the name of an account and the fields of the
// profile of it with the simple parser of the library, so that a name that
// holds no markup but an emoji is an emoji of the profile of it
// (packages/backend/src/server/api/endpoints/i/update.ts).
//
// Source: packages/backend/node_modules/mfm-js (simpleParser)
func ParseSimple(input string) []Node {
	p := &parser{input: input, linkFailures: map[string]map[int]map[int]bool{}}
	var nodes []Node
	for p.pos < len(p.input) {
		nodes = append(nodes, p.parseSimpleNode())
	}
	return mergeText(nodes)
}

// parseFullContent reads the whole markup of a text at the depth of the
// nesting the caller names.
//
// The library reads a text one character at a time and joins the characters
// that stand next to each other afterwards. The port reads one rune at a
// time, so that a character of the text stays whole even when it takes more
// than one byte.
func (p *parser) parseFullContent(depth int) []Node {
	var nodes []Node
	for p.pos < len(p.input) {
		before := p.pos
		node := p.parseFullNode(depth)
		if p.pos == before {
			node = p.readRuneText()
		}
		nodes = append(nodes, node)
	}
	return mergeText(nodes)
}

// parseFullNode reads one node of the whole markup at the place of the
// parser.
//
// The order of the rules is the order of the library, which tries the rules
// of the emoji and the blocks of the markup before the text.
//
// Source: packages/backend/node_modules/mfm-js (full rule)
func (p *parser) parseFullNode(depth int) Node {
	if node, ok := p.parseUnicodeEmoji(); ok {
		return node
	}
	if node, ok := p.parseCenterTag(depth); ok {
		return node
	}
	if node, ok := p.parseSmallTag(depth); ok {
		return node
	}
	if node, ok := p.parsePlainTag(); ok {
		return node
	}
	if node, ok := p.parseBoldTag(depth); ok {
		return node
	}
	if node, ok := p.parseItalicTag(depth); ok {
		return node
	}
	if node, ok := p.parseStrikeTag(depth); ok {
		return node
	}
	if node, ok := p.parseURLAlt(); ok {
		return node
	}
	if node, ok := p.parseBig(depth); ok {
		return node
	}
	if node, ok := p.parseBoldAsta(depth); ok {
		return node
	}
	if node, ok := p.parseItalicAsta(); ok {
		return node
	}
	if node, ok := p.parseBoldUnder(); ok {
		return node
	}
	if node, ok := p.parseItalicUnder(); ok {
		return node
	}
	if node, ok := p.parseCodeBlock(); ok {
		return node
	}
	if node, ok := p.parseInlineCode(); ok {
		return node
	}
	if node, ok := p.parseQuote(depth); ok {
		return node
	}
	if node, ok := p.parseMathBlock(); ok {
		return node
	}
	if node, ok := p.parseMathInline(); ok {
		return node
	}
	if node, ok := p.parseStrikeWave(depth); ok {
		return node
	}
	if node, ok := p.parseFn(depth); ok {
		return node
	}
	if node, ok := p.parseMention(); ok {
		return node
	}
	if node, ok := p.parseHashtag(); ok {
		return node
	}
	if node, ok := p.parseEmojiCode(); ok {
		return node
	}
	if node, ok := p.parseLink(depth); ok {
		return node
	}
	if node, ok := p.parseURL(); ok {
		return node
	}
	if node, ok := p.parseSearch(); ok {
		return node
	}
	return p.readRuneText()
}

// parseInlineNode reads one node of the markup that holds no block, at the
// place of the parser. The content of a marked node holds this markup and
// no block beside it, the way the library reads the content of the bold and
// of the other marks.
//
// Source: packages/backend/node_modules/mfm-js (inline rule)
func (p *parser) parseInlineNode(depth int) Node {
	if node, ok := p.parseUnicodeEmoji(); ok {
		return node
	}
	if node, ok := p.parseSmallTag(depth); ok {
		return node
	}
	if node, ok := p.parsePlainTag(); ok {
		return node
	}
	if node, ok := p.parseBoldTag(depth); ok {
		return node
	}
	if node, ok := p.parseItalicTag(depth); ok {
		return node
	}
	if node, ok := p.parseStrikeTag(depth); ok {
		return node
	}
	if node, ok := p.parseURLAlt(); ok {
		return node
	}
	if node, ok := p.parseBig(depth); ok {
		return node
	}
	if node, ok := p.parseBoldAsta(depth); ok {
		return node
	}
	if node, ok := p.parseItalicAsta(); ok {
		return node
	}
	if node, ok := p.parseBoldUnder(); ok {
		return node
	}
	if node, ok := p.parseItalicUnder(); ok {
		return node
	}
	if node, ok := p.parseInlineCode(); ok {
		return node
	}
	if node, ok := p.parseMathInline(); ok {
		return node
	}
	if node, ok := p.parseStrikeWave(depth); ok {
		return node
	}
	if node, ok := p.parseFn(depth); ok {
		return node
	}
	if node, ok := p.parseMention(); ok {
		return node
	}
	if node, ok := p.parseHashtag(); ok {
		return node
	}
	if node, ok := p.parseEmojiCode(); ok {
		return node
	}
	if node, ok := p.parseLink(depth); ok {
		return node
	}
	if node, ok := p.parseURL(); ok {
		return node
	}
	return p.readRuneText()
}

// parseSimpleNode reads one node of the simple markup at the place of the
// parser.
//
// The rules of the simple parser are the emoji of the Unicode, the custom
// emoji and the plain tag, and nothing beside them: the text of a field of
// an account holds no markup the account did not write for the profile of
// it.
//
// Source: packages/backend/node_modules/mfm-js (simple rule)
func (p *parser) parseSimpleNode() Node {
	if node, ok := p.parseUnicodeEmoji(); ok {
		return node
	}
	if node, ok := p.parseEmojiCode(); ok {
		return node
	}
	if node, ok := p.parsePlainTag(); ok {
		return node
	}
	return p.readRuneText()
}

// readRuneText reads the character that stands at the place of the parser
// as a text of its own.
func (p *parser) readRuneText() Node {
	_, size := utf8.DecodeRuneInString(p.input[p.pos:])
	node := Node{Kind: KindText, Text: p.input[p.pos : p.pos+size]}
	p.pos += size
	return node
}

// nestInlineItem reads one node of the content of a marked node, one level
// deeper than the node itself. When the nesting is too deep, the library
// reads a character of the text instead.
//
// Source: packages/backend/node_modules/mfm-js (nest)
func (p *parser) nestInlineItem(depth int) Node {
	if depth+1 < nestLimit {
		return p.parseInlineNode(depth + 1)
	}
	return p.readRuneText()
}

// optionNewline reads the newline that stands at the place of the parser,
// when there is one.
func (p *parser) optionNewline() {
	if n := newlineLen(p.input, p.pos); n > 0 {
		p.pos += n
	}
}

// skipNewline reads the newline that stands at the place of the parser.
func (p *parser) skipNewline() {
	p.pos += newlineLen(p.input, p.pos)
}

// atLineBegin reports whether the parser stands at the beginning of a line.
func (p *parser) atLineBegin() bool {
	return p.pos == 0 || p.input[p.pos-1] == '\n' || p.input[p.pos-1] == '\r'
}

// atLineEnd reports whether the parser stands at the end of a line.
func (p *parser) atLineEnd() bool {
	return newlineLen(p.input, p.pos) > 0 || p.pos >= len(p.input)
}

// newlineLen tells how long the newline that stands at the place of the
// text is, and it answers nothing when there is none. The library reads the
// pair of the returns before the returns alone and the line feed alone.
func newlineLen(input string, pos int) int {
	if pos >= len(input) {
		return 0
	}
	if input[pos] == '\r' {
		if pos+1 < len(input) && input[pos+1] == '\n' {
			return 2
		}
		return 1
	}
	if input[pos] == '\n' {
		return 1
	}
	return 0
}

// spaceLenAt tells how long the space that stands at the place of the text
// is, and it answers nothing when there is none. The spaces of the library
// are the plain space, the space of the full width and the tab.
func spaceLenAt(input string, pos int) int {
	if pos >= len(input) {
		return 0
	}
	switch input[pos] {
	case ' ', '\t':
		return 1
	}
	if strings.HasPrefix(input[pos:], "　") {
		return len("　")
	}
	return 0
}

// parseUnicodeEmoji reads the emoji of the Unicode that stands at the place
// of the parser.
//
// Source: packages/backend/node_modules/mfm-js (unicodeEmoji rule)
func (p *parser) parseUnicodeEmoji() (Node, bool) {
	emoji, ok := matchEmoji(p.input[p.pos:])
	if !ok {
		return Node{}, false
	}
	p.pos += len(emoji)
	if emoji == variationSelector16 {
		return Node{Kind: KindText, Text: emoji}, true
	}
	return Node{Kind: KindUnicodeEmoji, Emoji: emoji}, true
}

// parseCenterTag reads the text that is held between the tags of the
// center. The tags stand on lines of their own: the library reads one
// newline before the open and the close, and it holds the close only when
// the line ends behind it.
//
// Source: packages/backend/node_modules/mfm-js (centerTag rule)
func (p *parser) parseCenterTag(depth int) (Node, bool) {
	start := p.pos
	p.optionNewline()
	if !p.atLineBegin() {
		p.pos = start
		return Node{}, false
	}
	if !strings.HasPrefix(p.input[p.pos:], "<center>") {
		p.pos = start
		return Node{}, false
	}
	p.pos += len("<center>")
	p.optionNewline()
	var items []Node
	for p.pos < len(p.input) && !atOptionalNewlineThenClose(p.input, p.pos, "</center>") {
		items = append(items, p.nestInlineItem(depth))
	}
	if len(items) == 0 {
		p.pos = start
		return Node{}, false
	}
	p.optionNewline()
	if !strings.HasPrefix(p.input[p.pos:], "</center>") {
		p.pos = start
		return Node{}, false
	}
	p.pos += len("</center>")
	if !p.atLineEnd() {
		p.pos = start
		return Node{}, false
	}
	p.optionNewline()
	return Node{Kind: KindCenter, Children: mergeText(items)}, true
}

// parseDelimited reads a node that is held between an open and a close,
// such as the bold text between the tags of the bold or the text of the
// tada between two triples of the star.
//
// The library holds the reading of the open: when the close does not stand
// behind the text it read, the text stays a text of its own, so that the
// marks of the markup that stand alone stay in the text of the note. The
// rule only fails when the open itself does not stand at the place of the
// parser.
//
// Source: packages/backend/node_modules/mfm-js (seqOrText of the rules of
// the bold, the small, the italic, the strike and the big)
func (p *parser) parseDelimited(depth int, open, close string, makeNode func([]Node) Node) (Node, bool) {
	start := p.pos
	if !strings.HasPrefix(p.input[p.pos:], open) {
		return Node{}, false
	}
	p.pos += len(open)
	var items []Node
	for p.pos < len(p.input) && !strings.HasPrefix(p.input[p.pos:], close) {
		items = append(items, p.nestInlineItem(depth))
	}
	if len(items) > 0 && strings.HasPrefix(p.input[p.pos:], close) {
		p.pos += len(close)
		return makeNode(items), true
	}
	return Node{Kind: KindText, Text: p.input[start:p.pos]}, true
}

// parseSmallTag reads the text that is held between the tags of the small.
func (p *parser) parseSmallTag(depth int) (Node, bool) {
	return p.parseDelimited(depth, "<small>", "</small>", func(items []Node) Node {
		return Node{Kind: KindSmall, Children: mergeText(items)}
	})
}

// parsePlainTag reads the text that is held between the tags of the plain.
// The text of it is the text the writer wrote, with no markup of its own:
// the marks that stand inside a plain tag are marks of the text and not of
// the markup.
//
// Source: packages/backend/node_modules/mfm-js (plainTag rule)
func (p *parser) parsePlainTag() (Node, bool) {
	start := p.pos
	if !strings.HasPrefix(p.input[p.pos:], "<plain>") {
		return Node{}, false
	}
	p.pos += len("<plain>")
	p.optionNewline()
	contentStart := p.pos
	for p.pos < len(p.input) && !atOptionalNewlineThenClose(p.input, p.pos, "</plain>") {
		_, size := utf8.DecodeRuneInString(p.input[p.pos:])
		p.pos += size
	}
	content := p.input[contentStart:p.pos]
	if content == "" {
		p.pos = start
		return Node{}, false
	}
	p.optionNewline()
	if !strings.HasPrefix(p.input[p.pos:], "</plain>") {
		p.pos = start
		return Node{}, false
	}
	p.pos += len("</plain>")
	return Node{Kind: KindPlain, Children: []Node{{Kind: KindText, Text: content}}}, true
}

// parseBoldTag reads the text that is held between the tags of the bold.
func (p *parser) parseBoldTag(depth int) (Node, bool) {
	return p.parseDelimited(depth, "<b>", "</b>", func(items []Node) Node {
		return Node{Kind: KindBold, Children: mergeText(items)}
	})
}

// parseItalicTag reads the text that is held between the tags of the
// italic.
func (p *parser) parseItalicTag(depth int) (Node, bool) {
	return p.parseDelimited(depth, "<i>", "</i>", func(items []Node) Node {
		return Node{Kind: KindItalic, Children: mergeText(items)}
	})
}

// parseStrikeTag reads the text that is held between the tags of the
// strike.
func (p *parser) parseStrikeTag(depth int) (Node, bool) {
	return p.parseDelimited(depth, "<s>", "</s>", func(items []Node) Node {
		return Node{Kind: KindStrike, Children: mergeText(items)}
	})
}

// parseBig reads the text that is held between two triples of the star,
// which the renderer of the upstream reads as the call of the tada.
func (p *parser) parseBig(depth int) (Node, bool) {
	return p.parseDelimited(depth, "***", "***", func(items []Node) Node {
		return Node{Kind: KindFn, Name: "tada", Children: mergeText(items)}
	})
}

// parseBoldAsta reads the text that is held between two pairs of the star.
func (p *parser) parseBoldAsta(depth int) (Node, bool) {
	return p.parseDelimited(depth, "**", "**", func(items []Node) Node {
		return Node{Kind: KindBold, Children: mergeText(items)}
	})
}

// parseItalicAsta reads the text that is held between two stars, when the
// letters and the digits of the text stand alone in it, and when no letter
// or digit stands right before the first star.
//
// Source: packages/backend/node_modules/mfm-js (italicAsta rule)
func (p *parser) parseItalicAsta() (Node, bool) {
	return p.parseItalic("*")
}

// parseItalicUnder reads the text that is held between two marks of the
// underline, with the same content and the same look behind as the italic
// of the star.
//
// Source: packages/backend/node_modules/mfm-js (italicUnder rule)
func (p *parser) parseItalicUnder() (Node, bool) {
	return p.parseItalic("_")
}

// parseItalic reads the italic that is held between two single marks.
func (p *parser) parseItalic(mark string) (Node, bool) {
	start := p.pos
	if start > 0 {
		if before, _ := utf8.DecodeLastRuneInString(p.input[:start]); isAlphaNumRune(before) {
			return Node{}, false
		}
	}
	if !strings.HasPrefix(p.input[start:], mark) {
		return Node{}, false
	}
	p.pos++
	contentStart := p.pos
	for p.pos < len(p.input) {
		r, size := utf8.DecodeRuneInString(p.input[p.pos:])
		if !isAlphaNumOrSpace(r) {
			break
		}
		p.pos += size
	}
	content := p.input[contentStart:p.pos]
	if content == "" || !strings.HasPrefix(p.input[p.pos:], mark) {
		p.pos = start
		return Node{}, false
	}
	p.pos++
	return Node{Kind: KindItalic, Children: []Node{{Kind: KindText, Text: content}}}, true
}

// parseBoldUnder reads the text that is held between two pairs of the
// underline. The text of it holds the letters, the digits and the spaces
// alone, and no markup beside them.
//
// Source: packages/backend/node_modules/mfm-js (boldUnder rule)
func (p *parser) parseBoldUnder() (Node, bool) {
	start := p.pos
	if !strings.HasPrefix(p.input[p.pos:], "__") {
		return Node{}, false
	}
	p.pos += 2
	contentStart := p.pos
	for p.pos < len(p.input) {
		r, size := utf8.DecodeRuneInString(p.input[p.pos:])
		if !isAlphaNumOrSpace(r) {
			break
		}
		p.pos += size
	}
	content := p.input[contentStart:p.pos]
	if content == "" || !strings.HasPrefix(p.input[p.pos:], "__") {
		p.pos = start
		return Node{}, false
	}
	p.pos += 2
	return Node{Kind: KindBold, Children: []Node{{Kind: KindText, Text: content}}}, true
}

// parseURLAlt reads the address of a page that stands between the marks of
// the angle brackets, which hold every character of the address, even the
// ones the library leaves out of an address that is written without them.
//
// Source: packages/backend/node_modules/mfm-js (urlAlt rule)
func (p *parser) parseURLAlt() (Node, bool) {
	start := p.pos
	if p.linkLabel {
		return Node{}, false
	}
	if !strings.HasPrefix(p.input[p.pos:], "<") {
		return Node{}, false
	}
	pos := start + 1
	scheme := urlSchemeAt(p.input, pos)
	if scheme == "" {
		return Node{}, false
	}
	pos += len(scheme)
	contentStart := pos
	for pos < len(p.input) && p.input[pos] != '>' && spaceLenAt(p.input, pos) == 0 {
		_, size := utf8.DecodeRuneInString(p.input[pos:])
		pos += size
	}
	if pos == contentStart || pos >= len(p.input) || p.input[pos] != '>' {
		return Node{}, false
	}
	p.pos = pos + 1
	return Node{Kind: KindURL, URL: p.input[start+1 : pos]}, true
}

// parseCodeBlock reads the block of the code between the marks of the code.
// The open and the close stand on lines of their own, and the name of the
// language stands behind the open, alone on its line.
//
// Source: packages/backend/node_modules/mfm-js (codeBlock rule)
func (p *parser) parseCodeBlock() (Node, bool) {
	start := p.pos
	p.optionNewline()
	if !p.atLineBegin() {
		p.pos = start
		return Node{}, false
	}
	if !strings.HasPrefix(p.input[p.pos:], "```") {
		p.pos = start
		return Node{}, false
	}
	p.pos += 3
	langStart := p.pos
	for p.pos < len(p.input) && newlineLen(p.input, p.pos) == 0 {
		_, size := utf8.DecodeRuneInString(p.input[p.pos:])
		p.pos += size
	}
	lang := strings.TrimSpace(p.input[langStart:p.pos])
	if p.pos >= len(p.input) {
		p.pos = start
		return Node{}, false
	}
	p.skipNewline()
	codeStart := p.pos
	for p.pos < len(p.input) && !p.atCodeClose() {
		_, size := utf8.DecodeRuneInString(p.input[p.pos:])
		p.pos += size
	}
	code := p.input[codeStart:p.pos]
	if code == "" || p.pos >= len(p.input) {
		p.pos = start
		return Node{}, false
	}
	p.skipNewline()
	if !strings.HasPrefix(p.input[p.pos:], "```") {
		p.pos = start
		return Node{}, false
	}
	p.pos += 3
	if !p.atLineEnd() {
		p.pos = start
		return Node{}, false
	}
	p.optionNewline()
	return Node{Kind: KindBlockCode, Code: code, Lang: lang}, true
}

// atCodeClose reports whether the close of a block of code stands behind
// the line that begins at the place of the parser.
func (p *parser) atCodeClose() bool {
	n := newlineLen(p.input, p.pos)
	if n == 0 {
		return false
	}
	pos := p.pos + n
	if !strings.HasPrefix(p.input[pos:], "```") {
		return false
	}
	pos += 3
	return newlineLen(p.input, pos) > 0 || pos >= len(p.input)
}

// parseInlineCode reads the code between two backticks. The code holds no
// backtick, no acute accent and no line.
//
// Source: packages/backend/node_modules/mfm-js (inlineCode rule)
func (p *parser) parseInlineCode() (Node, bool) {
	start := p.pos
	if p.pos >= len(p.input) || p.input[p.pos] != '`' {
		return Node{}, false
	}
	p.pos++
	codeStart := p.pos
	for p.pos < len(p.input) && p.input[p.pos] != '`' &&
		!strings.HasPrefix(p.input[p.pos:], "´") && newlineLen(p.input, p.pos) == 0 {
		_, size := utf8.DecodeRuneInString(p.input[p.pos:])
		p.pos += size
	}
	code := p.input[codeStart:p.pos]
	if code == "" || p.pos >= len(p.input) || p.input[p.pos] != '`' {
		p.pos = start
		return Node{}, false
	}
	p.pos++
	return Node{Kind: KindInlineCode, Code: code}, true
}

// parseQuote reads the block of a quotation. The lines of the quotation
// carry the mark of the greater-than, and the library reads the lines as
// markup of their own, one level deeper than the quotation.
//
// The library reads up to two lines that stand before the quotation and up
// to two that stand behind it out of the text, because the quotation stands
// on lines of its own.
//
// Source: packages/backend/node_modules/mfm-js (quote rule)
func (p *parser) parseQuote(depth int) (Node, bool) {
	start := p.pos
	p.optionNewline()
	p.optionNewline()
	if !p.atLineBegin() {
		p.pos = start
		return Node{}, false
	}
	line, ok := p.readQuoteLine()
	if !ok {
		p.pos = start
		return Node{}, false
	}
	lines := []string{line}
	for {
		save := p.pos
		if newlineLen(p.input, p.pos) == 0 {
			break
		}
		p.skipNewline()
		line, ok := p.readQuoteLine()
		if !ok {
			p.pos = save
			break
		}
		lines = append(lines, line)
	}
	if len(lines) == 1 && lines[0] == "" {
		p.pos = start
		return Node{}, false
	}
	p.optionNewline()
	p.optionNewline()
	joined := &parser{input: strings.Join(lines, "\n"), linkLabel: p.linkLabel, linkFailures: p.linkFailures}
	return Node{Kind: KindQuote, Children: mergeText(joined.nestFullContent(depth))}, true
}

// readQuoteLine reads one line of a quotation at the place of the parser:
// the mark of the greater-than, the space that may follow it, and the rest
// of the line as the library wrote it.
func (p *parser) readQuoteLine() (string, bool) {
	if !strings.HasPrefix(p.input[p.pos:], ">") {
		return "", false
	}
	p.pos++
	if n := spaceLenAt(p.input, p.pos); n > 0 {
		p.pos += n
	}
	contentStart := p.pos
	for p.pos < len(p.input) && newlineLen(p.input, p.pos) == 0 {
		_, size := utf8.DecodeRuneInString(p.input[p.pos:])
		p.pos += size
	}
	return p.input[contentStart:p.pos], true
}

// nestFullContent reads the lines of a quote as markup of their own, one
// level deeper than the quote. When the nesting is too deep, the library
// reads the lines as plain text.
func (p *parser) nestFullContent(depth int) []Node {
	if depth+1 >= nestLimit {
		var nodes []Node
		for p.pos < len(p.input) {
			nodes = append(nodes, p.readRuneText())
		}
		return mergeText(nodes)
	}
	return p.parseFullContent(depth + 1)
}

// parseMathBlock reads the block of the mathematics. The open and the close
// stand on lines of their own, the way the marks of the code do.
//
// Source: packages/backend/node_modules/mfm-js (mathBlock rule)
func (p *parser) parseMathBlock() (Node, bool) {
	start := p.pos
	p.optionNewline()
	if !p.atLineBegin() {
		p.pos = start
		return Node{}, false
	}
	if !strings.HasPrefix(p.input[p.pos:], "\\[") {
		p.pos = start
		return Node{}, false
	}
	p.pos += 2
	p.optionNewline()
	codeStart := p.pos
	for p.pos < len(p.input) && !atOptionalNewlineThenClose(p.input, p.pos, "\\]") {
		_, size := utf8.DecodeRuneInString(p.input[p.pos:])
		p.pos += size
	}
	code := p.input[codeStart:p.pos]
	if code == "" {
		p.pos = start
		return Node{}, false
	}
	p.optionNewline()
	if !strings.HasPrefix(p.input[p.pos:], "\\]") {
		p.pos = start
		return Node{}, false
	}
	p.pos += 2
	if !p.atLineEnd() {
		p.pos = start
		return Node{}, false
	}
	p.optionNewline()
	return Node{Kind: KindMathBlock, Code: code}, true
}

// parseMathInline reads the formula that is held between the marks of the
// mathematics of the line. The formula holds no line and no close.
//
// Source: packages/backend/node_modules/mfm-js (mathInline rule)
func (p *parser) parseMathInline() (Node, bool) {
	start := p.pos
	if !strings.HasPrefix(p.input[p.pos:], "\\(") {
		return Node{}, false
	}
	p.pos += 2
	codeStart := p.pos
	for p.pos < len(p.input) && !strings.HasPrefix(p.input[p.pos:], "\\)") &&
		newlineLen(p.input, p.pos) == 0 {
		_, size := utf8.DecodeRuneInString(p.input[p.pos:])
		p.pos += size
	}
	code := p.input[codeStart:p.pos]
	if code == "" || !strings.HasPrefix(p.input[p.pos:], "\\)") {
		p.pos = start
		return Node{}, false
	}
	p.pos += 2
	return Node{Kind: KindMathInline, Code: code}, true
}

// parseStrikeWave reads the text that is held between two pairs of the
// tilde. The text of it holds no line and no pair of the tilde.
//
// Source: packages/backend/node_modules/mfm-js (strikeWave rule)
func (p *parser) parseStrikeWave(depth int) (Node, bool) {
	start := p.pos
	if !strings.HasPrefix(p.input[p.pos:], "~~") {
		return Node{}, false
	}
	p.pos += 2
	var items []Node
	for p.pos < len(p.input) && !strings.HasPrefix(p.input[p.pos:], "~~") &&
		newlineLen(p.input, p.pos) == 0 {
		items = append(items, p.nestInlineItem(depth))
	}
	if len(items) > 0 && strings.HasPrefix(p.input[p.pos:], "~~") {
		p.pos += 2
		return Node{Kind: KindStrike, Children: mergeText(items)}, true
	}
	return Node{Kind: KindText, Text: p.input[start:p.pos]}, true
}

// parseFn reads the call of a function of the markup, such as the call of
// the tada or of the spin. The call holds the name of the function, the
// arguments of it behind a dot, and the content of it behind a space, and
// the library reads the content as markup of its own.
//
// When a part of the call after the open does not stand, the text the
// library read stays a text of its own.
//
// Source: packages/backend/node_modules/mfm-js (fn rule)
func (p *parser) parseFn(depth int) (Node, bool) {
	start := p.pos
	text := func() (Node, bool) {
		return Node{Kind: KindText, Text: p.input[start:p.pos]}, true
	}
	if !strings.HasPrefix(p.input[p.pos:], "$[") {
		return Node{}, false
	}
	p.pos += 2
	nameLen := matchASCIIToken(p.input[p.pos:], "_")
	if nameLen == 0 {
		return text()
	}
	name := p.input[p.pos : p.pos+nameLen]
	p.pos += nameLen
	if strings.HasPrefix(p.input[p.pos:], ".") {
		argsStart := p.pos
		if size, ok := readFnArgs(p.input[p.pos+1:]); ok {
			p.pos += 1 + size
		} else {
			p.pos = argsStart
		}
	}
	if !strings.HasPrefix(p.input[p.pos:], " ") {
		return text()
	}
	p.pos++
	var items []Node
	for p.pos < len(p.input) && !strings.HasPrefix(p.input[p.pos:], "]") {
		items = append(items, p.nestInlineItem(depth))
	}
	if len(items) == 0 || !strings.HasPrefix(p.input[p.pos:], "]") {
		return text()
	}
	p.pos++
	return Node{Kind: KindFn, Name: name, Children: mergeText(items)}, true
}

// readFnArgs reads the arguments of a call of a function, which stand behind
// the dot that follows the name of the call, and it tells how much of the
// text they hold.
//
// Source: packages/backend/node_modules/mfm-js (args of the fn rule)
func readFnArgs(rest string) (int, bool) {
	pos := 0
	size, ok := readFnArg(rest)
	if !ok {
		return 0, false
	}
	pos += size
	for strings.HasPrefix(rest[pos:], ",") {
		save := pos
		pos++
		size, ok := readFnArg(rest[pos:])
		if !ok {
			pos = save
			break
		}
		pos += size
	}
	return pos, true
}

// readFnArg reads one argument of a call of a function, which is a name,
// alone or behind the mark of equality with a value.
func readFnArg(rest string) (int, bool) {
	size := matchASCIIToken(rest, "_")
	if size == 0 {
		return 0, false
	}
	pos := size
	if strings.HasPrefix(rest[pos:], "=") {
		if valueSize := matchASCIIToken(rest[pos+1:], "_.-"); valueSize > 0 {
			pos += 1 + valueSize
		}
	}
	return pos, true
}

// matchASCIIToken tells how much of the text holds the letters and the
// digits of the ASCII, beside the marks the caller names, the way the
// library reads a name with the mark of either case.
func matchASCIIToken(text string, extra string) int {
	count := 0
	for count < len(text) {
		ch := text[count]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || strings.IndexByte(extra, ch) >= 0 {
			count++
			continue
		}
		break
	}
	return count
}

// parseMention reads the mention of an account.
//
// The library reads the name of the account and the instance of it with the
// marks that may stand in them, and it reads the marks that stand at the end
// of a name out of it. When nothing of the name or of the instance is left,
// or when a mark stands at the beginning of one, the mention is no mention,
// and the text the library read stays a text. The marks that the reading
// leaves out of a mention stay in the text, because the place of the mention
// ends behind the account it names.
//
// Source: packages/backend/node_modules/mfm-js (mention rule)
func (p *parser) parseMention() (Node, bool) {
	start := p.pos
	if p.linkLabel {
		return Node{}, false
	}
	if p.pos >= len(p.input) || p.input[p.pos] != '@' {
		return Node{}, false
	}
	pos := start + 1
	nameStart := pos
	for pos < len(p.input) && isMentionByte(p.input[pos]) {
		pos++
	}
	username := p.input[nameStart:pos]
	if username == "" {
		return Node{}, false
	}
	host := ""
	hasHost := false
	if pos < len(p.input) && p.input[pos] == '@' {
		hostStart := pos + 1
		hostEnd := hostStart
		for hostEnd < len(p.input) && isMentionByte(p.input[hostEnd]) {
			hostEnd++
		}
		if hostEnd > hostStart {
			host = p.input[hostStart:hostEnd]
			hasHost = true
			pos = hostEnd
		}
	}
	if start > 0 {
		if before, _ := utf8.DecodeLastRuneInString(p.input[:start]); isAlphaNumRune(before) {
			return Node{}, false
		}
	}
	invalid := false
	name := username
	if hasHost {
		host = strings.TrimRight(host, ".-")
		if host == "" {
			invalid = true
		}
	}
	trimmed := strings.TrimRight(username, ".-")
	if trimmed != username {
		if !hasHost || host == "" {
			name = trimmed
		} else {
			invalid = true
		}
	}
	if name == "" || name[0] == '.' || name[0] == '-' {
		invalid = true
	}
	if hasHost && host != "" && (host[0] == '.' || host[0] == '-') {
		invalid = true
	}
	if invalid {
		p.pos = pos
		return Node{Kind: KindText, Text: p.input[start:pos]}, true
	}
	acct := "@" + name
	if hasHost && host != "" {
		acct += "@" + host
	}
	p.pos = start + len(acct)
	return Node{Kind: KindMention, Username: name, Host: host, Acct: acct}, true
}

// isMentionByte reports whether a character stands in the name of an
// account or in the instance of one, the way the library reads them with
// the mark of either case.
func isMentionByte(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
		(ch >= '0' && ch <= '9') || ch == '_' || ch == '.' || ch == '-'
}

// parseHashtag reads the topic that follows a hash.
//
// The library holds the topic in the brackets of the ASCII and of the full
// width, so that a bracket that stands inside the topic does not end it, and
// it refuses a topic that holds digits alone or that follows a letter or a
// digit of a word.
//
// Source: packages/backend/node_modules/mfm-js (hashtag rule)
func (p *parser) parseHashtag() (Node, bool) {
	start := p.pos
	if p.linkLabel {
		return Node{}, false
	}
	if p.pos >= len(p.input) || p.input[p.pos] != '#' {
		return Node{}, false
	}
	p.pos++
	tagStart := p.pos
	for {
		next, ok := p.readHashtagItem(0)
		if !ok {
			break
		}
		p.pos = next
	}
	tag := p.input[tagStart:p.pos]
	if tag == "" {
		p.pos = start
		return Node{}, false
	}
	if start > 0 {
		if before, _ := utf8.DecodeLastRuneInString(p.input[:start]); isAlphaNumRune(before) {
			p.pos = start
			return Node{}, false
		}
	}
	if isAllDigits(tag) {
		p.pos = start
		return Node{}, false
	}
	return Node{Kind: KindHashtag, Name: tag}, true
}

// hashtagBracketPairs are the pairs of the brackets that the library holds
// inside a topic of a hash.
var hashtagBracketPairs = []struct{ open, close string }{
	{"(", ")"},
	{"[", "]"},
	{"「", "」"},
	{"（", "）"},
}

// readHashtagItem reads one item of a topic of a hash at the place of the
// parser, and it tells where the item ends.
//
// Source: packages/backend/node_modules/mfm-js (innerItem of the hashtag)
func (p *parser) readHashtagItem(depth int) (int, bool) {
	for _, pair := range hashtagBracketPairs {
		if !strings.HasPrefix(p.input[p.pos:], pair.open) {
			continue
		}
		save := p.pos
		p.pos += len(pair.open)
		for {
			if depth+1 < nestLimit {
				if next, ok := p.readHashtagItem(depth + 1); ok {
					p.pos = next
					continue
				}
			}
			if next, ok := p.readHashtagChar(); ok {
				p.pos = next
				continue
			}
			break
		}
		if strings.HasPrefix(p.input[p.pos:], pair.close) {
			p.pos += len(pair.close)
			return p.pos, true
		}
		p.pos = save
	}
	return p.readHashtagChar()
}

// readHashtagChar reads the character that stands at the place of the
// parser when it holds inside a topic of a hash, and it tells where it ends.
func (p *parser) readHashtagChar() (int, bool) {
	if p.pos >= len(p.input) {
		return 0, false
	}
	r, size := utf8.DecodeRuneInString(p.input[p.pos:])
	if isHashtagExcludedRune(r) {
		return 0, false
	}
	return p.pos + size, true
}

// isHashtagExcludedRune reports whether a character ends a topic of a hash
// when it stands outside the brackets of one.
func isHashtagExcludedRune(r rune) bool {
	return strings.ContainsRune(" \t　.,!?#'\":/[]【】()「」（）<>\r\n", r)
}

// parseEmojiCode reads the name of a custom emoji between two colons.
//
// The library reads a colon that stands at the beginning of a line or that
// does not follow a letter or a digit, and it holds the colon only when no
// letter or digit stands behind the second one. The name holds the letters,
// the digits and the marks of every script and the characters `_ + -`, which
// are the names the instance accepts (emoji.ValidName), so that an emoji of
// any script reads the way the administration writes it down.
//
// Source: packages/backend/node_modules/mfm-js (emojiCode rule)
func (p *parser) parseEmojiCode() (Node, bool) {
	start := p.pos
	if p.pos >= len(p.input) || p.input[p.pos] != ':' {
		return Node{}, false
	}
	p.pos++
	nameStart := p.pos
	for p.pos < len(p.input) {
		r, size := utf8.DecodeRuneInString(p.input[p.pos:])
		if !isEmojiNameRune(r) {
			break
		}
		p.pos += size
	}
	name := p.input[nameStart:p.pos]
	if name == "" || p.pos >= len(p.input) || p.input[p.pos] != ':' {
		p.pos = start
		return Node{}, false
	}
	p.pos++
	if !p.atLineEnd() {
		after, _ := utf8.DecodeRuneInString(p.input[p.pos:])
		if unicode.IsLetter(after) || unicode.IsNumber(after) {
			p.pos = start
			return Node{}, false
		}
	}
	return Node{Kind: KindEmojiCode, Name: name}, true
}

// isEmojiNameRune reports whether a character belongs to the name of a custom
// emoji.
//
// The rule is the one of the names the instance accepts: the letters, the
// digits and the marks of every script, and the characters `_ + -`.
func isEmojiNameRune(r rune) bool {
	switch {
	case unicode.IsLetter(r), unicode.IsNumber(r), unicode.IsMark(r):
		return true
	case r == '_', r == '+', r == '-':
		return true
	default:
		return false
	}
}

// parseLink reads the link of a label and an address, such as the link of
// the text of a label and the address behind it in brackets.
//
// The label holds the markup of the line, without a mention, a hashtag, an
// address or a link of its own, and it ends at the bracket of the label or
// at a line. When the address does not stand behind the label, the library
// keeps the places of the failure of the link, so that it does not read the
// same failing link again at every character of a text that holds many
// brackets.
//
// Source: packages/backend/node_modules/mfm-js (link rule)
func (p *parser) parseLink(depth int) (Node, bool) {
	start := p.pos
	if p.linkLabel {
		return Node{}, false
	}
	open := 0
	if strings.HasPrefix(p.input[p.pos:], "?[") {
		open = 2
	} else if strings.HasPrefix(p.input[p.pos:], "[") {
		open = 1
	} else {
		return Node{}, false
	}
	failures := p.linkLabelFailures(depth)
	var boundaries []int
	var label []Node
	latest := start + open
	for !failures[latest] {
		boundaries = append(boundaries, latest)
		if latest >= len(p.input) {
			break
		}
		p.pos = latest
		item, ok := p.readLabelItem(depth)
		if !ok {
			break
		}
		label = append(label, item)
		latest = p.pos
	}
	if len(label) == 0 {
		p.pos = start
		return Node{}, false
	}
	url := ""
	after := 0
	if !failures[latest] {
		p.pos = latest
		if read, end, ok := p.readAfterLabel(); ok {
			url = read
			after = end
		}
	}
	if after == 0 {
		for _, boundary := range boundaries {
			failures[boundary] = true
		}
		p.pos = start
		return Node{}, false
	}
	p.pos = after
	return Node{Kind: KindLink, URL: url, Children: mergeText(label)}, true
}

// linkLabelFailures returns the places where a link failed to close in the
// text of the parser at the depth of the nesting the caller names.
func (p *parser) linkLabelFailures(depth int) map[int]bool {
	byInput, ok := p.linkFailures[p.input]
	if !ok {
		byInput = map[int]map[int]bool{}
		p.linkFailures[p.input] = byInput
	}
	failures, ok := byInput[depth]
	if !ok {
		failures = map[int]bool{}
		byInput[depth] = failures
	}
	return failures
}

// readLabelItem reads one node of the label of a link at the place of the
// parser, one level deeper than the link.
//
// Source: packages/backend/node_modules/mfm-js (labelItem of the link)
func (p *parser) readLabelItem(depth int) (Node, bool) {
	if p.pos >= len(p.input) || p.input[p.pos] == ']' || newlineLen(p.input, p.pos) > 0 {
		return Node{}, false
	}
	if depth+1 >= nestLimit {
		return p.readRuneText(), true
	}
	saved := p.linkLabel
	p.linkLabel = true
	node := p.parseInlineNode(depth + 1)
	p.linkLabel = saved
	return node, true
}

// readAfterLabel reads the address that stands behind the label of a link,
// behind the bracket of the label and the bracket of the address.
//
// Source: packages/backend/node_modules/mfm-js (afterLabel of the link)
func (p *parser) readAfterLabel() (string, int, bool) {
	save := p.pos
	if !strings.HasPrefix(p.input[p.pos:], "](") {
		return "", 0, false
	}
	p.pos += 2
	node, ok := p.parseURLAlt()
	if !ok {
		node, ok = p.parseURL()
	}
	if !ok || node.Kind != KindURL {
		p.pos = save
		return "", 0, false
	}
	if p.pos >= len(p.input) || p.input[p.pos] != ')' {
		p.pos = save
		return "", 0, false
	}
	url := node.URL
	p.pos++
	return url, p.pos, true
}

// parseURL reads the address of a page that is written without brackets.
//
// The library reads the scheme of the address in the small letters alone,
// and it leaves the dots and the commas of the end of the address out of it,
// so that a sentence that ends with an address holds its own mark. An
// address that holds nothing behind its scheme is a text and not an
// address.
//
// Source: packages/backend/node_modules/mfm-js (url rule)
func (p *parser) parseURL() (Node, bool) {
	start := p.pos
	if p.linkLabel {
		return Node{}, false
	}
	scheme := urlSchemeAt(p.input, p.pos)
	if scheme == "" {
		return Node{}, false
	}
	p.pos += len(scheme)
	bodyStart := p.pos
	for {
		next, ok := p.readURLItem(0)
		if !ok {
			break
		}
		p.pos = next
	}
	body := p.input[bodyStart:p.pos]
	if body == "" {
		p.pos = start
		return Node{}, false
	}
	content := strings.TrimRight(body, ".,")
	if content == "" {
		return Node{Kind: KindText, Text: p.input[start:p.pos]}, true
	}
	p.pos = bodyStart + len(content)
	return Node{Kind: KindURL, URL: scheme + content}, true
}

// urlBracketPairs are the pairs of the brackets that the library holds
// inside the body of an address.
var urlBracketPairs = []struct{ open, close string }{
	{"(", ")"},
	{"[", "]"},
}

// readURLItem reads one item of the body of an address at the place of the
// parser, and it tells where the item ends.
//
// Source: packages/backend/node_modules/mfm-js (innerItem of the url)
func (p *parser) readURLItem(depth int) (int, bool) {
	for _, pair := range urlBracketPairs {
		if !strings.HasPrefix(p.input[p.pos:], pair.open) {
			continue
		}
		save := p.pos
		p.pos += len(pair.open)
		for {
			if depth+1 < nestLimit {
				if next, ok := p.readURLItem(depth + 1); ok {
					p.pos = next
					continue
				}
			}
			if next, ok := p.readURLChar(); ok {
				p.pos = next
				continue
			}
			break
		}
		if strings.HasPrefix(p.input[p.pos:], pair.close) {
			p.pos += len(pair.close)
			return p.pos, true
		}
		p.pos = save
	}
	return p.readURLChar()
}

// readURLChar reads the character that stands at the place of the parser
// when it holds inside the body of an address, and it tells where it ends.
func (p *parser) readURLChar() (int, bool) {
	if p.pos >= len(p.input) {
		return 0, false
	}
	r, size := utf8.DecodeRuneInString(p.input[p.pos:])
	if !isURLCharRune(r) {
		return 0, false
	}
	return p.pos + size, true
}

// isURLCharRune reports whether a character stands in the body of an
// address that is written without brackets.
func isURLCharRune(r rune) bool {
	return isAlphaNumRune(r) || strings.ContainsRune(".,_/:%#@$&?!~=+-", r)
}

// urlSchemeAt reads the scheme of an address at the place of the text, in
// the small letters the library reads it with.
func urlSchemeAt(input string, pos int) string {
	if strings.HasPrefix(input[pos:], "https://") {
		return "https://"
	}
	if strings.HasPrefix(input[pos:], "http://") {
		return "http://"
	}
	return ""
}

// parseSearch reads a line that asks the world for a search, such as the
// line `misskey 検索`.
//
// The mark of the search stands behind a space at the end of a line, alone
// or in the brackets of a link, with the letters of it in either case, and
// the words to search for stand before the space. The library reads the
// newline that stands before the line and the one that stands behind it out
// of the text, because the line of a search stands on a line of its own.
//
// Source: packages/backend/node_modules/mfm-js (search rule)
func (p *parser) parseSearch() (Node, bool) {
	start := p.pos
	p.optionNewline()
	if !p.atLineBegin() {
		p.pos = start
		return Node{}, false
	}
	queryStart := p.pos
	for p.pos < len(p.input) && newlineLen(p.input, p.pos) == 0 && !atSearchEnd(p.input, p.pos) {
		_, size := utf8.DecodeRuneInString(p.input[p.pos:])
		p.pos += size
	}
	query := p.input[queryStart:p.pos]
	space := spaceLenAt(p.input, p.pos)
	if query == "" || space == 0 {
		p.pos = start
		return Node{}, false
	}
	spaceText := p.input[p.pos : p.pos+space]
	p.pos += space
	button := searchButtonLen(p.input[p.pos:])
	if button == 0 {
		p.pos = start
		return Node{}, false
	}
	buttonText := p.input[p.pos : p.pos+button]
	p.pos += button
	if !p.atLineEnd() {
		p.pos = start
		return Node{}, false
	}
	p.optionNewline()
	return Node{Kind: KindSearch, Query: query, Content: query + spaceText + buttonText}, true
}

// atSearchEnd reports whether the mark of the search stands at the place of
// the text, behind the space that ends the words of the search and before
// the end of the line.
func atSearchEnd(input string, pos int) bool {
	space := spaceLenAt(input, pos)
	if space == 0 {
		return false
	}
	pos += space
	button := searchButtonLen(input[pos:])
	if button == 0 {
		return false
	}
	pos += button
	return newlineLen(input, pos) > 0 || pos >= len(input)
}

// searchButtonLen tells how much of the text holds the mark of the search,
// alone or in the brackets of a link, and it answers nothing when there is
// none.
func searchButtonLen(text string) int {
	if strings.HasPrefix(text, "[") {
		if inner := searchWordLen(text[1:]); inner > 0 && strings.HasPrefix(text[1+inner:], "]") {
			return 1 + inner + 1
		}
	}
	return searchWordLen(text)
}

// searchWordLen tells how much of the text holds the mark of the search
// without brackets, and it answers nothing when there is none.
func searchWordLen(text string) int {
	if strings.HasPrefix(text, "検索") {
		return len("検索")
	}
	if len(text) >= len("search") && strings.EqualFold(text[:len("search")], "search") {
		return len("search")
	}
	return 0
}

// atOptionalNewlineThenClose reports whether the close of a node stands at
// the place of the text, behind a newline that may stand before it.
func atOptionalNewlineThenClose(input string, pos int, close string) bool {
	if strings.HasPrefix(input[pos:], close) {
		return true
	}
	if n := newlineLen(input, pos); n > 0 {
		return strings.HasPrefix(input[pos+n:], close)
	}
	return false
}

// mergeText joins the texts that stand next to each other.
//
// The library `mfm-js` joins them the same way, and the upstream backend
// relies on it, because a text that holds a line break becomes a text with
// a break in it.
func mergeText(nodes []Node) []Node {
	var out []Node
	for _, node := range nodes {
		if len(out) > 0 && node.Kind == KindText && out[len(out)-1].Kind == KindText {
			out[len(out)-1].Text += node.Text
			continue
		}
		out = append(out, node)
	}
	return out
}

// isAlphaNumRune reports whether a character is a letter or a digit of the
// ASCII, the way the library reads them with the mark of either case.
func isAlphaNumRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// isAlphaNumOrSpace reports whether a character stands in the content of the
// italic of the star and of the underline and of the bold of the underline,
// which hold the letters, the digits and the spaces alone.
func isAlphaNumOrSpace(r rune) bool {
	return isAlphaNumRune(r) || r == ' ' || r == '\t' || r == '　'
}

// isAllDigits reports whether a text holds digits alone.
func isAllDigits(text string) bool {
	if text == "" {
		return false
	}
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return false
		}
	}
	return true
}
