/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package urlpreview

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// neteaseSongPage holds the tags of the page of a song of Netease Cloud
// Music. The tags of its landing page name the site instead of the song,
// which is what a reader saw when the fragment of the address was dropped.
const neteaseSongPage = `<!DOCTYPE html><html><head>
<title>New Boy - 房东的猫/陈婧霏 - 单曲 - 网易云音乐</title>
<meta property="og:title" content="New Boy" />
<meta property="og:image" content="http://p1.music.126.net/cover.jpg" />
<meta property="og:description" content="歌曲名《New Boy》，由 房东的猫、陈婧霏 演唱" />
<meta property="og:site_name" content="网易云音乐" />
</head><body></body></html>`

func TestNormalizeHashRoute(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "song route",
			in:   "https://music.163.com/#/song?id=1857630559",
			want: "https://music.163.com/song?id=1857630559",
		},
		{
			name: "playlist route with a query",
			in:   "https://music.163.com/#/playlist?id=7408676699&userid=1",
			want: "https://music.163.com/playlist?id=7408676699&userid=1",
		},
		{
			name: "route in the form of a path",
			in:   "https://music.163.com/#/song/1857630559",
			want: "https://music.163.com/song/1857630559",
		},
		{
			name: "mobile host",
			in:   "https://y.music.163.com/#/song?id=1",
			want: "https://y.music.163.com/song?id=1",
		},
		{
			name: "host in another case",
			in:   "https://MUSIC.163.COM/#/song?id=1",
			want: "https://MUSIC.163.COM/song?id=1",
		},
		{
			name: "a second fragment is not a part of the route",
			in:   "https://music.163.com/#/song?id=1#extra",
			want: "https://music.163.com/song?id=1",
		},
		{
			name: "an address without a fragment is left alone",
			in:   "https://music.163.com/song?id=1",
			want: "https://music.163.com/song?id=1",
		},
		{
			name: "a plain anchor is dropped",
			in:   "https://music.163.com/song?id=1#comments",
			want: "https://music.163.com/song?id=1",
		},
		{
			name: "the route of another site is dropped",
			in:   "https://example.com/#/song?id=1",
			want: "https://example.com/",
		},
		{
			name: "the anchor of another site is dropped",
			in:   "https://example.com/page#section",
			want: "https://example.com/page",
		},
		{
			name: "a host in the fragment is not a route",
			in:   "https://music.163.com/#//evil.com/song?id=1",
			want: "https://music.163.com/",
		},
		{
			name: "an address in the fragment is not a route",
			in:   "https://music.163.com/#https://evil.com/song?id=1",
			want: "https://music.163.com/",
		},
		{
			name: "a route under another path is dropped",
			in:   "https://music.163.com/m/#/song?id=1",
			want: "https://music.163.com/m/",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := NormalizeHashRoute(c.in); got != c.want {
				t.Errorf("NormalizeHashRoute(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// recordingTransport answers the requests of a reader with the page of a
// song and remembers the addresses it was asked for.
type recordingTransport struct {
	addresses []string
}

func (tr *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	tr.addresses = append(tr.addresses, req.URL.String())

	body := ""
	switch {
	case req.Method == http.MethodGet && req.Header.Get("accept") == htmlAccept:
		body = neteaseSongPage
	case req.Method == http.MethodGet && strings.Contains(req.Header.Get("accept"), "json"):
		body = `{"title":"New Boy","url":"https://music.163.com/song?id=1","player":{},"sensitive":false}`
	}

	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

func TestSummalyReadsThePageOfAHashRoute(t *testing.T) {
	transport := &recordingTransport{}

	result, err := Summaly(context.Background(), "https://music.163.com/#/song?id=1857630559", Options{
		Transport: transport,
	})
	if err != nil {
		t.Fatalf("Summaly returned an error: %v", err)
	}

	if len(transport.addresses) == 0 {
		t.Fatal("Summaly sent no request")
	}
	if got, want := transport.addresses[0], "https://music.163.com/song?id=1857630559"; got != want {
		t.Errorf("the page read is %q, want %q", got, want)
	}
	if result.URL != "https://music.163.com/song?id=1857630559" {
		t.Errorf("the address of the summary is %q, want the address of the song", result.URL)
	}
	if result.Title == nil || *result.Title != "New Boy" {
		t.Errorf("the title of the summary is %v, want the name of the song", result.Title)
	}
	if result.Sitename == nil || *result.Sitename != "网易云音乐" {
		t.Errorf("the site of the summary is %v, want 网易云音乐", result.Sitename)
	}
	if result.Thumbnail == nil || *result.Thumbnail != "http://p1.music.126.net/cover.jpg" {
		t.Errorf("the picture of the summary is %v, want the cover of the song", result.Thumbnail)
	}
}

func TestSummalyFromProxyNamesThePageOfAHashRoute(t *testing.T) {
	transport := &recordingTransport{}

	if _, err := SummalyFromProxy(context.Background(),
		"https://summary.example/", "https://music.163.com/#/song?id=1857630559",
		Options{Transport: transport}); err != nil {
		t.Fatalf("SummalyFromProxy returned an error: %v", err)
	}

	if len(transport.addresses) == 0 {
		t.Fatal("SummalyFromProxy sent no request")
	}
	request, err := url.Parse(transport.addresses[0])
	if err != nil {
		t.Fatalf("the address of the service is not a valid one: %v", err)
	}
	if got, want := request.Query().Get("url"), "https://music.163.com/song?id=1857630559"; got != want {
		t.Errorf("the service was asked for %q, want %q", got, want)
	}
}
