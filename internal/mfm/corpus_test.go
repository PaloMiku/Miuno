/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package mfm

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

// The corpus holds the inputs of the tests of the library `mfm-js`
// 0.27.0 with the trees that the library answers for them, so that the
// parser of the port is read against the library itself rather than
// against a table of cases that a hand wrote for it.
//
// The trees of the corpus leave the props that the port does not keep
// out: the `brackets` of an address, the `silent` of a link and the
// `args` of a call of a function, none of which the renderer of the
// port reads.

type corpusCase struct {
	Mode  string          `json:"mode"`
	Input string          `json:"input"`
	Tree  json.RawMessage `json:"tree"`
}

type corpusFile struct {
	Cases []corpusCase `json:"cases"`
}

// TestParserReadsCorpus reads every input of the corpus with the parser of the
// port and holds its tree against the tree of the library.
func TestParserReadsCorpus(t *testing.T) {
	body, err := os.ReadFile("testdata/mfm-corpus.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus corpusFile
	if err := json.Unmarshal(body, &corpus); err != nil {
		t.Fatal(err)
	}

	for _, one := range corpus.Cases {
		t.Run(one.Mode+" "+one.Input, func(t *testing.T) {
			var want any
			if err := json.Unmarshal(one.Tree, &want); err != nil {
				t.Fatal(err)
			}

			var got any
			switch one.Mode {
			case "full":
				got = documentJSON(Parse(one.Input))
			case "simple":
				got = documentJSON(ParseSimple(one.Input))
			default:
				t.Skipf("the corpus holds a mode the port does not read: %s", one.Mode)
			}

			if !reflect.DeepEqual(got, want) {
				t.Errorf("the tree of the parser is not the tree of the library\n input: %q\n   got: %s\n  want: %s",
					one.Input, compactJSON(t, got), compactJSON(t, want))
			}
		})
	}
}

// documentJSON writes a tree of the port in the shape the corpus writes
// the trees of the library in.
func documentJSON(nodes []Node) []any {
	out := make([]any, 0, len(nodes))
	for _, node := range nodes {
		out = append(out, nodeJSON(node))
	}
	return out
}

func nodeJSON(node Node) map[string]any {
	out := map[string]any{"type": node.Kind}
	if props := propsJSON(node); props != nil {
		out["props"] = props
	}
	if len(node.Children) > 0 {
		out["children"] = documentJSON(node.Children)
	}
	return out
}

func propsJSON(node Node) map[string]any {
	switch node.Kind {
	case KindText:
		return map[string]any{"text": node.Text}
	case KindUnicodeEmoji:
		return map[string]any{"emoji": node.Emoji}
	case KindEmojiCode, KindFn:
		return map[string]any{"name": node.Name}
	case KindHashtag:
		return map[string]any{"hashtag": node.Name}
	case KindMention:
		var host any
		if node.Host != "" {
			host = node.Host
		}
		return map[string]any{"username": node.Username, "host": host, "acct": node.Acct}
	case KindURL:
		return map[string]any{"url": node.URL}
	case KindLink:
		return map[string]any{"url": node.URL}
	case KindInlineCode:
		return map[string]any{"code": node.Code}
	case KindBlockCode:
		var lang any
		if node.Lang != "" {
			lang = node.Lang
		}
		return map[string]any{"code": node.Code, "lang": lang}
	case KindMathInline, KindMathBlock:
		return map[string]any{"formula": node.Code}
	case KindSearch:
		return map[string]any{"query": node.Query, "content": node.Content}
	}
	return nil
}

func compactJSON(t *testing.T, value any) string {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(body), "\u200b", "\\u200b")
}
