/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package blog

import (
	"strings"
	"testing"
)

// TestSanitizeHTMLKeepsTheMarkupOfTheEditor checks the tags and the marks of
// the editor that the reader draws.
func TestSanitizeHTMLKeepsTheMarkupOfTheEditor(t *testing.T) {
	input := `<h2>Title</h2><p><strong>bold</strong> <em>italic</em> <s>gone</s></p>` +
		`<ul><li>one</li></ul><blockquote><p>quoted</p></blockquote>` +
		`<pre><code class="language-go">fmt.Println("hi")</code></pre><hr>`

	got := sanitizeHTML(input)

	for _, want := range []string{"<h2>Title</h2>", "<strong>bold</strong>", "<em>italic</em>", "<s>gone</s>", "<ul><li>one</li></ul>", "<blockquote><p>quoted</p></blockquote>", `<code class="language-go">`, "<hr>"} {
		if !strings.Contains(got, want) {
			t.Errorf("the sanitized body does not hold %q: %s", want, got)
		}
	}
}

// TestSanitizeHTMLDropsScripts checks that a script and its body are gone
// rather than escaped into the article.
func TestSanitizeHTMLDropsScripts(t *testing.T) {
	input := `<p>before</p><script>alert("xss")</script><style>body{display:none}</style><p>after</p>`

	got := sanitizeHTML(input)

	if strings.Contains(got, "alert") || strings.Contains(got, "display:none") {
		t.Errorf("the script or the sheet survived the sanitizer: %s", got)
	}
	if !strings.Contains(got, "<p>before</p>") || !strings.Contains(got, "<p>after</p>") {
		t.Errorf("the prose around the script was lost: %s", got)
	}
}

// TestSanitizeHTMLDropsEventAttributes checks that an attribute the reader
// does not need is not written, and that an inline event handler has no way
// into the body.
func TestSanitizeHTMLDropsEventAttributes(t *testing.T) {
	input := `<p onclick="alert(1)" style="color:red">text</p>` +
		`<img src="/files/abc" onerror="alert(2)" alt="a">` +
		`<a href="https://example.com" onmouseover="alert(3)">link</a>`

	got := sanitizeHTML(input)

	for _, unwanted := range []string{"onclick", "onerror", "onmouseover", "style="} {
		if strings.Contains(got, unwanted) {
			t.Errorf("the sanitized body still holds %q: %s", unwanted, got)
		}
	}
	if !strings.Contains(got, `src="/files/abc"`) {
		t.Errorf("the picture of the drive was dropped: %s", got)
	}
	if !strings.Contains(got, `href="https://example.com"`) {
		t.Errorf("the link was dropped: %s", got)
	}
}

// TestSanitizeHTMLDropsDangerousAddresses checks the schemes a browser must
// not be asked to follow.
func TestSanitizeHTMLDropsDangerousAddresses(t *testing.T) {
	cases := []string{
		`<a href="javascript:alert(1)">x</a>`,
		`<a href="JaVaScRiPt:alert(1)">x</a>`,
		"<a href=\"java\nscript:alert(1)\">x</a>",
		`<a href="data:text/html,<script>alert(1)</script>">x</a>`,
		`<img src="javascript:alert(1)">`,
		`<img src="data:image/svg+xml,<svg onload=alert(1)>">`,
		`<a href="vbscript:msgbox(1)">x</a>`,
	}

	for _, input := range cases {
		got := sanitizeHTML(input)
		for _, scheme := range []string{"javascript:", "JaVaScRiPt:", "data:", "vbscript:"} {
			if strings.Contains(got, scheme) {
				t.Errorf("the sanitizer kept the scheme %q of %q: %s", scheme, input, got)
			}
		}
	}
}

// TestSanitizeHTMLEscapesText checks that the words around the markup are
// written as text rather than as markup.
func TestSanitizeHTMLEscapesText(t *testing.T) {
	got := sanitizeHTML(`<p>1 &lt; 2 &amp; 3</p>`)
	if !strings.Contains(got, "1 &lt; 2 &amp; 3") {
		t.Errorf("the text was not escaped: %s", got)
	}
}

// TestSanitizeHTMLDropsUnknownTagsButKeepsTheirText checks a paste of a
// document that the editor does not write.
func TestSanitizeHTMLDropsUnknownTagsButKeepsTheirText(t *testing.T) {
	got := sanitizeHTML(`<table><tr><td>kept</td></tr></table>`)
	if strings.Contains(got, "<table") || strings.Contains(got, "<td") {
		t.Errorf("the table survived the sanitizer: %s", got)
	}
	if !strings.Contains(got, "kept") {
		t.Errorf("the text of the table was lost: %s", got)
	}
}

// TestReadingMinutesOf checks the estimate that the reader of the article
// sees.
func TestReadingMinutesOf(t *testing.T) {
	cases := []struct {
		name string
		body string
		want int
	}{
		{name: "an empty body", body: "", want: 1},
		{name: "a short note", body: "<p>a few words</p>", want: 1},
		{name: "chinese characters", body: "<p>" + strings.Repeat("字", 800) + "</p>", want: 2},
		{name: "latin words", body: "<p>" + strings.Repeat("word ", 400) + "</p>", want: 2},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := readingMinutesOf(test.body); got != test.want {
				t.Errorf("the estimate is %d minutes, expected %d", got, test.want)
			}
		})
	}
}

// TestSummaryOf checks the fallback summary of an article whose author left
// the summary empty.
func TestSummaryOf(t *testing.T) {
	got := summaryOf("<p>one</p><p>two</p>")
	if got != "one two" {
		t.Errorf("the summary is %q", got)
	}

	long := summaryOf("<p>" + strings.Repeat("a", 300) + "</p>")
	if !strings.HasSuffix(long, "…") {
		t.Errorf("the long summary was not cut: %q", long)
	}
}

// TestSlugOf checks the address of an article.
func TestSlugOf(t *testing.T) {
	cases := []struct {
		title string
		id    string
		want  string
	}{
		{title: "Hello World", id: "abcDEFGHIJ", want: "hello-world-cDEFGHIJ"},
		{title: "  ", id: "0123456789", want: "post-23456789"},
		{title: "中文标题", id: "abcdefghij", want: "post-cdefghij"},
		{title: "A  B", id: "abcdefghij", want: "a-b-cdefghij"},
	}

	for _, test := range cases {
		if got := slugOf(test.title, test.id); got != test.want {
			t.Errorf("the slug of %q is %q, expected %q", test.title, got, test.want)
		}
	}
}

// TestCleanTags checks the tags of a write.
func TestCleanTags(t *testing.T) {
	got, err := cleanTags([]string{" #go ", "go", "", "中文", "a/b"})
	if err != nil {
		t.Fatalf("the tags were refused: %v", err)
	}
	want := []string{"go", "中文", "a/b"}
	if len(got) != len(want) {
		t.Fatalf("the tags are %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("the tag %d is %q, expected %q", i, got[i], want[i])
		}
	}
}
