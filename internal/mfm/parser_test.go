/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package mfm

import (
	"reflect"
	"testing"
)

// TestParserReadsSearch checks that a line that ends with the mark of the search
// is read as the node of a search, and that a line without the mark is left to
// the text.
//
// The library `mfm-js` reads the whole line: the mark stands behind a space at the
// end of a line, alone or in the brackets of a link, and the words to search for
// stand before the space. The parser reads the newline before the line and the one
// behind it as its own, so a line of a search holds a node of its own.
//
// Source: packages/backend/node_modules/mfm-js (search rule)
func TestParserReadsSearch(t *testing.T) {
	tests := []struct {
		text string
		want []Node
	}{
		{
			text: "misskey 検索",
			want: []Node{{Kind: KindSearch, Query: "misskey", Content: "misskey 検索"}},
		},
		{
			text: "misskey search",
			want: []Node{{Kind: KindSearch, Query: "misskey", Content: "misskey search"}},
		},
		{
			text: "misskey [検索]",
			want: []Node{{Kind: KindSearch, Query: "misskey", Content: "misskey [検索]"}},
		},
		{
			text: "misskey [Search]",
			want: []Node{{Kind: KindSearch, Query: "misskey", Content: "misskey [Search]"}},
		},
		{
			text: "foo bar 検索",
			want: []Node{{Kind: KindSearch, Query: "foo bar", Content: "foo bar 検索"}},
		},
		{
			text: "foo 検索 検索",
			want: []Node{{Kind: KindSearch, Query: "foo 検索", Content: "foo 検索 検索"}},
		},
		{
			text: "foo　検索",
			want: []Node{{Kind: KindSearch, Query: "foo", Content: "foo　検索"}},
		},
		{
			text: "hello\nmisskey 検索",
			want: []Node{
				{Kind: KindText, Text: "hello"},
				{Kind: KindSearch, Query: "misskey", Content: "misskey 検索"},
			},
		},
		{
			text: "hello\n\nmisskey 検索",
			want: []Node{
				{Kind: KindText, Text: "hello\n"},
				{Kind: KindSearch, Query: "misskey", Content: "misskey 検索"},
			},
		},
		{
			text: "misskey 検索\nrest",
			want: []Node{
				{Kind: KindSearch, Query: "misskey", Content: "misskey 検索"},
				{Kind: KindText, Text: "rest"},
			},
		},
		{
			text: "a\r\nmisskey 検索",
			want: []Node{
				{Kind: KindText, Text: "a"},
				{Kind: KindSearch, Query: "misskey", Content: "misskey 検索"},
			},
		},
		{
			text: "検索",
			want: []Node{{Kind: KindText, Text: "検索"}},
		},
		{
			text: "misskey検索",
			want: []Node{{Kind: KindText, Text: "misskey検索"}},
		},
		{
			text: "misskey 検索more",
			want: []Node{{Kind: KindText, Text: "misskey 検索more"}},
		},
	}

	for _, test := range tests {
		got := Parse(test.text)
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("Parse(%q) = %v, want %v", test.text, got, test.want)
		}
	}
}

// TestParserKeepsEdgesBesideCorpus checks the places where the corpus of the
// library leaves a branch unstated: a backslash in a topic of a hash, the selector
// of the emoji presentation as a text that still takes a place, and the name of an
// emoji of the markup holding the ASCII letters alone.
//
// Source: packages/backend/node_modules/mfm-js (hashtag, unicodeEmoji and
// emojiCode rules)
func TestParserKeepsEdgesBesideCorpus(t *testing.T) {
	tests := []struct {
		text string
		want []Node
	}{
		{
			text: `#\Foo"`,
			want: []Node{
				{Kind: KindHashtag, Name: `\Foo`},
				{Kind: KindText, Text: `"`},
			},
		},
		{
			text: "#Fo\\!",
			want: []Node{
				{Kind: KindHashtag, Name: `Fo\`},
				{Kind: KindText, Text: "!"},
			},
		},
		{
			text: `[#b*\]`,
			want: []Node{
				{Kind: KindText, Text: "["},
				{Kind: KindHashtag, Name: `b*\`},
				{Kind: KindText, Text: "]"},
			},
		},
		{
			text: "️ MFM 書き方 123 [Search]",
			want: []Node{{Kind: KindText, Text: "️ MFM 書き方 123 [Search]"}},
		},
		{
			text: "あ:ba検索:い",
			want: []Node{{Kind: KindText, Text: "あ:ba検索:い"}},
		},
	}

	for _, test := range tests {
		got := Parse(test.text)
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("Parse(%q) = %v, want %v", test.text, got, test.want)
		}
	}
}
