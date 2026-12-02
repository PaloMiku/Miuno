/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package activitypub holds the parts of the federation that the port shares
// with the upstream backend.
//
// The upstream backend turns the markup of a note into the HTML of it and
// puts that HTML into the field `content` of the document of the note, so
// that the instances of the other networks read the note. The port does the
// same.
//
// Source: packages/backend/src/core/activitypub/ApMfmService.ts
// Source: packages/backend/src/core/MfmService.ts
package activitypub

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/PaloMiku/miuno/internal/mfm"
)

// RemoteUser is an account of another instance that a note mentions.
//
// The upstream backend reads the mentioned remote users out of the note and
// it uses them to write the address of the mention in the HTML of the note.
type RemoteUser struct {
	Username string
	Host     string
	URI      string
	URL      string
}

// emojiCodePrefix and emojiCodeSuffix hold the zero width spaces that the
// upstream backend puts around the name of a custom emoji.
//
// The spaces keep a client that does not know the emoji from showing the
// name of it as plain text.
//
// Source: packages/backend/src/core/MfmService.ts
const (
	emojiCodePrefix = "\u200B"
	emojiCodeSuffix = "\u200B"
)

// NoteContent is the result of the conversion of the markup of a note.
//
// The upstream backend puts the HTML of the note into the field `content` of
// the document of the note, and it leaves the field `_misskey_content` out
// when the note holds nothing of the markup of Misskey.
type NoteContent struct {
	// Content is the HTML of the note.
	Content string

	// NoMisskeyContent tells that the note holds nothing of the markup of
	// Misskey.
	NoMisskeyContent bool
}

// ToHTML converts the markup of a note into the HTML of it.
//
// The rules of the conversion are the ones of the upstream
// `packages/backend/src/core/MfmService.ts`.
//
// Source: packages/backend/src/core/MfmService.ts
func ToHTML(text string, mentionedRemoteUsers []RemoteUser, extraHTML string, instanceURL string) NoteContent {
	nodes := mfm.Parse(text)

	noMisskeyContent := extraHTML == "" && mfm.IsPlain(nodes)

	return NoteContent{
		Content:          renderNodes(nodes, mentionedRemoteUsers, instanceURL) + extraHTML,
		NoMisskeyContent: noMisskeyContent,
	}
}

// renderNodes renders a list of nodes into HTML.
func renderNodes(nodes []mfm.Node, mentionedRemoteUsers []RemoteUser, instanceURL string) string {
	var out strings.Builder
	for _, node := range nodes {
		out.WriteString(renderNode(node, mentionedRemoteUsers, instanceURL))
	}
	return out.String()
}

// renderNode renders one node into HTML.
func renderNode(node mfm.Node, mentionedRemoteUsers []RemoteUser, instanceURL string) string {
	switch node.Kind {
	case mfm.KindText:
		return renderText(node.Text)

	case mfm.KindBold:
		return "<b>" + renderNodes(node.Children, mentionedRemoteUsers, instanceURL) + "</b>"

	case mfm.KindItalic:
		return "<i>" + renderNodes(node.Children, mentionedRemoteUsers, instanceURL) + "</i>"

	case mfm.KindStrike:
		return "<del>" + renderNodes(node.Children, mentionedRemoteUsers, instanceURL) + "</del>"

	case mfm.KindSmall:
		return "<small>" + renderNodes(node.Children, mentionedRemoteUsers, instanceURL) + "</small>"

	case mfm.KindCenter:
		return `<div style="text-align: center;">` + renderNodes(node.Children, mentionedRemoteUsers, instanceURL) + "</div>"

	case mfm.KindPlain:
		return "<span>" + renderNodes(node.Children, mentionedRemoteUsers, instanceURL) + "</span>"

	case mfm.KindInlineCode:
		return "<code>" + escapeHTML(node.Code) + "</code>"

	case mfm.KindBlockCode:
		return "<pre><code>" + escapeHTML(node.Code) + "</code></pre>"

	case mfm.KindMathInline:
		return "<code>" + escapeHTML(node.Code) + "</code>"

	case mfm.KindMathBlock:
		return "<pre><code>" + escapeHTML(node.Code) + "</code></pre>"

	case mfm.KindQuote:
		return "<blockquote>" + renderNodes(node.Children, mentionedRemoteUsers, instanceURL) + "</blockquote>"

	case mfm.KindHashtag:
		href := instanceURL + "/tags/" + encodeURIComponent(node.Name)
		return `<a href="` + escapeHTML(href) + `" rel="tag">#` + escapeHTML(node.Name) + "</a>"

	case mfm.KindEmojiCode:
		// The upstream backend wraps the name of a custom emoji in zero width
		// spaces, so that a client that does not know the emoji does not show
		// the name of it as plain text.
		//
		// Source: packages/backend/src/core/MfmService.ts
		return emojiCodePrefix + ":" + escapeHTML(node.Name) + ":" + emojiCodeSuffix

	case mfm.KindUnicodeEmoji:
		return node.Emoji

	case mfm.KindMention:
		return renderMention(node, mentionedRemoteUsers, instanceURL)

	case mfm.KindLink:
		return renderLink(node, mentionedRemoteUsers, instanceURL)

	case mfm.KindURL:
		return renderURL(node.URL)

	case mfm.KindFn:
		return renderFn(node, mentionedRemoteUsers, instanceURL)

	case mfm.KindSearch:
		return `<a href="https://www.google.com/search?q=` + escapeHTML(encodeURIComponent(node.Query)) + `">` + escapeHTML(node.Content) + "</a>"
	}

	return ""
}

// renderText renders a text of a note.
//
// The upstream backend turns the line breaks of a text into the breaks of
// the HTML, and it escapes the text itself.
//
// Source: packages/backend/src/core/MfmService.ts
func renderText(text string) string {
	if !strings.ContainsAny(text, "\r\n") {
		return escapeHTML(text)
	}

	lines := splitHTMLLines(text)
	var out strings.Builder
	for i, line := range lines {
		if i > 0 {
			out.WriteString("<br />")
		}
		out.WriteString(escapeHTML(line))
	}
	return out.String()
}

// splitHTMLLines splits a text into the lines of it, and it holds the lines
// that hold nothing: the upstream backend turns every break of a line into
// the break of the HTML, and the breaks that stand next to each other hold
// a line that holds nothing between them.
//
// The upstream backend splits a text with the form `\r\n|\r|\n`, so the two
// marks of a break that stands together are one break and not two.
//
// Source: packages/backend/src/core/MfmService.ts (toHtml, text handler)
func splitHTMLLines(text string) []string {
	lines := make([]string, 0, strings.Count(text, "\n")+1)
	start := 0
	for index := 0; index < len(text); index++ {
		switch text[index] {
		case '\r':
			lines = append(lines, text[start:index])
			if index+1 < len(text) && text[index+1] == '\n' {
				index++
			}
			start = index + 1
		case '\n':
			lines = append(lines, text[start:index])
			start = index + 1
		}
	}
	return append(lines, text[start:])
}

// renderMention renders the mention of an account.
//
// The upstream backend writes the address of the account of the mention in
// the HTML, and it uses the address of the account of the other instance
// when it knows it.
//
// Source: packages/backend/src/core/MfmService.ts
func renderMention(node mfm.Node, mentionedRemoteUsers []RemoteUser, instanceURL string) string {
	var href string
	found := false
	for _, remote := range mentionedRemoteUsers {
		if !strings.EqualFold(remote.Username, node.Username) {
			continue
		}
		// The upstream backend tells the host of the account of the mention
		// and the host of the account it knows apart, and it matches the two
		// only when they hold the same instance: a mention of the instance
		// names no account of the other instances, and a mention of the
		// other instances names no account of the instance, even when the
		// name of the account is the same.
		//
		// Source: packages/backend/src/core/MfmService.ts (toHtml, mention handler)
		if (remote.Host == "") != (node.Host == "") {
			continue
		}
		if remote.Host != "" && node.Host != "" && !strings.EqualFold(remote.Host, node.Host) {
			continue
		}
		if remote.URL != "" {
			href = remote.URL
		} else if remote.URI != "" {
			href = remote.URI
		}
		found = true
		break
	}

	if !found {
		acct := strings.TrimSuffix(node.Acct, "@"+instanceURL)
		href = instanceURL + "/" + acct
	}

	// The upstream backend writes the name of the account as a plain text
	// when it knows the account of the mention but the record of it holds
	// no address at all.
	//
	// Source: packages/backend/src/core/MfmService.ts (toHtml, mention handler)
	if href == "" {
		return escapeHTML(node.Acct)
	}

	parsed, err := url.Parse(href)
	if err != nil {
		return escapeHTML(node.Acct)
	}
	return `<a href="` + escapeHTML(parsed.String()) + `" class="u-url mention">` + escapeHTML(node.Acct) + "</a>"
}

// renderLink renders a link of a note.
//
// Source: packages/backend/src/core/MfmService.ts
func renderLink(node mfm.Node, mentionedRemoteUsers []RemoteUser, instanceURL string) string {
	href, ok := normaliseURL(node.URL)
	if !ok {
		return "[" + renderNodes(node.Children, mentionedRemoteUsers, instanceURL) + "](" + escapeHTML(node.URL) + ")"
	}
	return `<a href="` + escapeHTML(href) + `">` + renderNodes(node.Children, mentionedRemoteUsers, instanceURL) + "</a>"
}

// renderURL renders an address of a page that stands on its own.
//
// Source: packages/backend/src/core/MfmService.ts
func renderURL(raw string) string {
	href, ok := normaliseURL(raw)
	if !ok {
		return escapeHTML(raw)
	}
	return `<a href="` + escapeHTML(href) + `">` + escapeHTML(raw) + "</a>"
}

// renderFn renders the call of a function of the markup.
//
// The upstream backend knows two of the calls, the one of the time and the
// one of the ruby, and it renders the others as italic text.
//
// Source: packages/backend/src/core/MfmService.ts
func renderFn(node mfm.Node, mentionedRemoteUsers []RemoteUser, instanceURL string) string {
	inner := renderNodes(node.Children, mentionedRemoteUsers, instanceURL)

	switch node.Name {
	case "unixtime":
		text := ""
		if len(node.Children) > 0 && node.Children[0].Kind == mfm.KindText {
			text = node.Children[0].Text
		}
		stamp := unixToISO(text)
		if stamp == "" {
			return "<i>" + inner + "</i>"
		}
		return `<time datetime="` + escapeHTML(stamp) + `">` + escapeHTML(stamp) + "</time>"

	case "ruby":
		if len(node.Children) == 1 {
			text := ""
			if node.Children[0].Kind == mfm.KindText {
				text = node.Children[0].Text
			}
			parts := strings.SplitN(text, " ", 2)
			if len(parts) == 2 {
				return "<ruby>" + escapeHTML(parts[0]) + "<rp>(</rp><rt>" + escapeHTML(parts[1]) + "</rt><rp>)</rp></ruby>"
			}
			return "<i>" + inner + "</i>"
		}
		if len(node.Children) > 0 {
			last := node.Children[len(node.Children)-1]
			text := ""
			if last.Kind == mfm.KindText {
				text = last.Text
			}
			rest := renderNodes(node.Children[:len(node.Children)-1], mentionedRemoteUsers, instanceURL)
			return "<ruby>" + rest + "<rp>(</rp><rt>" + escapeHTML(strings.TrimSpace(text)) + "</rt><rp>)</rp></ruby>"
		}
		return "<i>" + inner + "</i>"
	}

	return "<i>" + inner + "</i>"
}

// escapeHTML escapes the characters of a text the way the upstream backend
// escapes them.
//
// Source: packages/backend/src/misc/escape-html.ts
func escapeHTML(text string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#039;",
	)
	return replacer.Replace(text)
}

// encodeURIComponent escapes the characters of a text the way the function
// `encodeURIComponent` of the runtime of Node escapes them.
//
// The upstream backend writes the address of a topic of a hash with that
// function, and the function leaves the marks of the ASCII that stand for
// themselves alone, such as the parenthesis and the star, while it escapes
// every other character.
//
// Source: packages/backend/src/core/MfmService.ts
func encodeURIComponent(text string) string {
	var out strings.Builder
	for _, ch := range text {
		if isURIComponentSafe(ch) {
			out.WriteRune(ch)
			continue
		}
		for _, b := range []byte(string(ch)) {
			out.WriteString("%")
			fmt.Fprintf(&out, "%02X", b)
		}
	}
	return out.String()
}

// isURIComponentSafe reports whether a character stands for itself in the
// text that the function `encodeURIComponent` of the runtime of Node writes.
//
// The marks that stand for themselves are the letters, the digits and the
// marks of the ASCII that stand for a character and not for a part of the
// address.
//
// Source: packages/backend/src/core/MfmService.ts
func isURIComponentSafe(ch rune) bool {
	switch {
	case ch >= 'a' && ch <= 'z':
		return true
	case ch >= 'A' && ch <= 'Z':
		return true
	case ch >= '0' && ch <= '9':
		return true
	}

	switch ch {
	case '-', '_', '.', '!', '~', '*', '\'', '(', ')':
		return true
	}

	return false
}
