/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package mfm reads the markup of the notes of Misskey.
//
// The upstream backend parses the markup of a note with the library
// `mfm-js` and it renders the tree of it into HTML. The port parses the same
// markup with the same rules, so that the notes of the port and the notes of
// the upstream backend read the same in the federation.
//
// The package holds two things:
//
//   - the parser of the markup, in parser.go, which follows the rules of the
//     library `mfm-js` 0.27.0;
//   - the readers of the parts of a text that the upstream backend reads
//     with the MFM parser, which are the custom emojis and the hashtags of a
//     note.
//
// Source: packages/backend/src/core/MfmService.ts
// Source: packages/backend/src/core/activitypub/ApMfmService.ts
package mfm

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

var (
)

// ExtractHashtags returns the hashtags of a text.
//
// The hashtags keep the case they were written with, the way the upstream
// implementation does it.
func ExtractHashtags(text string) []string {
	return CollectHashtags(Parse(text))
}

// ExtractEmojis returns the custom emojis of a text.
//
// The text of a field of an account, such as the name of it, the upstream
// backend reads with the simple parser of the library, so a field of an
// account reads its emoji with ExtractEmojisOfSimple.
//
// The upstream implementation only takes the names that are at most one
// hundred characters long, because the longer ones are no emojis.
func ExtractEmojis(text string) []string {
	return CollectEmojiNames(Parse(text))
}

// ExtractEmojisOfSimple returns the custom emojis of the simple markup of a
// field of an account.
//
// The upstream backend reads the name of an account and the fields of the
// profile of it with the simple parser of the library, which knows the
// emoji alone, so that a name that holds no markup but an emoji holds the
// emoji (packages/backend/src/server/api/endpoints/i/update.ts).
func ExtractEmojisOfSimple(text string) []string {
	return CollectEmojiNames(ParseSimple(text))
}

// CollectHashtags returns the hashtags of the trees of a markup.
//
// The hashtags keep the order they were written in, and the ones that
// stand in the trees twice are read once, the way the upstream
// implementation keeps them (packages/backend/src/misc/extract-hashtags.ts).
func CollectHashtags(nodes []Node) []string {
	var out []string
	seen := map[string]bool{}
	Walk(nodes, func(node Node) {
		if node.Kind != KindHashtag || node.Name == "" || seen[node.Name] {
			return
		}
		seen[node.Name] = true
		out = append(out, node.Name)
	})
	return out
}

// CollectEmojiNames returns the names of the custom emojis of the trees of
// a markup.
//
// The names keep the order they were written in, and the ones that stand in
// the trees twice are read once, the way the upstream implementation keeps
// them. The names that are longer than one hundred characters are no
// emojis (packages/backend/src/misc/extract-custom-emojis-from-mfm.ts).
func CollectEmojiNames(nodes []Node) []string {
	var out []string
	seen := map[string]bool{}
	Walk(nodes, func(node Node) {
		if node.Kind != KindEmojiCode || node.Name == "" || len(node.Name) > 100 || seen[node.Name] {
			return
		}
		seen[node.Name] = true
		out = append(out, node.Name)
	})
	return out
}

// Walk visits every node of the trees, the branch before the leaves in it.
func Walk(nodes []Node, visit func(Node)) {
	for _, node := range nodes {
		visit(node)
		Walk(node.Children, visit)
	}
}

// NormalizeTag renders a hashtag the way the upstream implementation stores
// it.
//
// The upstream implementation applies the compatibility normalisation of
// Unicode before it lower cases the tag, so that a tag that is written in
// full width characters is the same tag as the one that is written in half
// width characters.
func NormalizeTag(tag string) string {
	return strings.ToLower(norm.NFKC.String(tag))
}
