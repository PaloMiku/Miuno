/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import "testing"

// TestTheHTMLOfATextHoldsTheBreaksOfTheLinesOfIt checks that the HTML of a
// note holds a break of the HTML for every break of a line of the text of
// it, even for the lines that hold nothing.
//
// The upstream backend splits the text of a note with the form
// `\r\n|\r|\n` and it puts a break of the HTML between the lines of it, so
// the breaks that stand next to each other hold a line that holds nothing
// between them, and the break of the carriage return and the line feed is
// one break and not two.
//
// Source: packages/backend/src/core/MfmService.ts (toHtml, text handler)
func TestTheHTMLOfATextHoldsTheBreaksOfTheLinesOfIt(t *testing.T) {
	tests := []struct {
		text string
		want string
	}{
		{text: "a\n\nb", want: "a<br /><br />b"},
		{text: "a\r\nb", want: "a<br />b"},
		{text: "a\rb", want: "a<br />b"},
		{text: "a\n", want: "a<br />"},
		{text: "a\n\n", want: "a<br /><br />"},
	}

	for _, test := range tests {
		got := ToHTML(test.text, nil, "", "https://miuno.example").Content
		if got != test.want {
			t.Errorf("ToHTML(%q) = %q, want %q", test.text, got, test.want)
		}
	}
}

// TestTheHTMLOfASearchNamesTheWordsAndTheButtonOfIt checks that the HTML of
// a line of a search holds the address of the search and the line of it.
//
// The upstream backend writes the words of the search into the address of
// it the way the function `encodeURIComponent` writes them, and it escapes
// the whole line of the search into the text of the link of it.
//
// Source: packages/backend/src/core/MfmService.ts (toHtml, search handler)
func TestTheHTMLOfASearchNamesTheWordsAndTheButtonOfIt(t *testing.T) {
	tests := []struct {
		text string
		want string
	}{
		{
			text: "misskey 検索",
			want: `<a href="https://www.google.com/search?q=misskey">misskey 検索</a>`,
		},
		{
			text: "a&b search",
			want: `<a href="https://www.google.com/search?q=a%26b">a&amp;b search</a>`,
		},
	}

	for _, test := range tests {
		got := ToHTML(test.text, nil, "", "https://miuno.example").Content
		if got != test.want {
			t.Errorf("ToHTML(%q) = %q, want %q", test.text, got, test.want)
		}
	}
}

// TestTheHTMLOfAMentionTellsTheHostsOfTheAccountsApart checks that the HTML
// of a mention holds the address of the account it names.
//
// The upstream backend matches the account of a mention and the account it
// knows only when the two hold the same instance, so a mention of the
// instance names no account of the other instances and a mention of the
// other instances names no account of the instance, even when the name of
// the account is the same. The mention of an account it does not know holds
// the address of the account on the instance of the note.
//
// Source: packages/backend/src/core/MfmService.ts (toHtml, mention handler)
func TestTheHTMLOfAMentionTellsTheHostsOfTheAccountsApart(t *testing.T) {
	remote := RemoteUser{
		Username: "bob",
		Host:     "remote.example",
		URI:      "https://remote.example/users/bob",
	}
	local := RemoteUser{
		Username: "bob",
		Host:     "",
		URI:      "https://miuno.example/users/bob",
	}

	tests := []struct {
		text    string
		remotes []RemoteUser
		want    string
	}{
		{
			text:    "@bob",
			remotes: []RemoteUser{remote},
			want:    `<a href="https://miuno.example/@bob" class="u-url mention">@bob</a>`,
		},
		{
			text:    "@bob@remote.example",
			remotes: []RemoteUser{remote},
			want:    `<a href="https://remote.example/users/bob" class="u-url mention">@bob@remote.example</a>`,
		},
		{
			text:    "@bob@REMOTE.example",
			remotes: []RemoteUser{remote},
			want:    `<a href="https://remote.example/users/bob" class="u-url mention">@bob@REMOTE.example</a>`,
		},
		{
			text:    "@bob@remote.example",
			remotes: []RemoteUser{local},
			want:    `<a href="https://miuno.example/@bob@remote.example" class="u-url mention">@bob@remote.example</a>`,
		},
		{
			text:    "@bob",
			remotes: []RemoteUser{local},
			want:    `<a href="https://miuno.example/users/bob" class="u-url mention">@bob</a>`,
		},
	}

	for _, test := range tests {
		got := ToHTML(test.text, test.remotes, "", "https://miuno.example").Content
		if got != test.want {
			t.Errorf("ToHTML(%q) = %q, want %q", test.text, got, test.want)
		}
	}
}
