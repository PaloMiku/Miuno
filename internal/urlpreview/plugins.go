/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package urlpreview

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

// amazonHosts holds the hosts of the site of Amazon that the plugin of the
// upstream library reads.
var amazonHosts = map[string]bool{
	"www.amazon.com":    true,
	"www.amazon.co.jp":  true,
	"www.amazon.ca":     true,
	"www.amazon.com.br": true,
	"www.amazon.com.mx": true,
	"www.amazon.co.uk":  true,
	"www.amazon.de":     true,
	"www.amazon.fr":     true,
	"www.amazon.it":     true,
	"www.amazon.es":     true,
	"www.amazon.nl":     true,
	"www.amazon.cn":     true,
	"www.amazon.in":     true,
	"www.amazon.au":     true,
}

// testAmazon tells whether the page is a page of the site of Amazon.
func testAmazon(target *url.URL) bool {
	return amazonHosts[target.Hostname()]
}

// summarizeAmazon reads the page of a product of the site of Amazon.
//
// The upstream plugin reads the parts of the page that the site of Amazon
// names with the identifiers of its elements, and it sends the agent of the
// library of the upstream project and no language.
func summarizeAmazon(ctx context.Context, f *fetcher, target *url.URL, opts Options) (*Result, error) {
	scraper := f.with(Options{
		FollowRedirects:       true,
		UserAgent:             DefaultUserAgent,
		ResponseTimeout:       opts.ResponseTimeout,
		OperationTimeout:      opts.OperationTimeout,
		ContentLengthLimit:    opts.ContentLengthLimit,
		ContentLengthRequired: opts.ContentLengthRequired,
	})

	_, body, err := scraper.scraping(ctx, target.String(), "")
	if err != nil {
		return nil, err
	}

	doc := parseDocument(body)

	title := text(doc.find(idSelector("title")))

	description := text(doc.find(idSelector("productDescription")))
	if description == "" {
		description = doc.contentOf(tagSelector("meta", attr("name", "description")))
	}

	thumbnail := attributeOf(doc.find(idSelector("landingImage")), "src")

	twitterCard := doc.contentOf(tagSelector("meta", attr("name", "twitter:card")))
	if twitterCard == "" {
		twitterCard = doc.contentOf(tagSelector("meta", attr("property", "twitter:card")))
	}

	playerURL := doc.contentOf(tagSelector("meta", attr("property", "twitter:player")))
	if playerURL == "" {
		playerURL = doc.contentOf(tagSelector("meta", attr("name", "twitter:player")))
	}

	playerWidth := doc.contentOf(tagSelector("meta", attr("property", "twitter:player:width")))
	if playerWidth == "" {
		playerWidth = doc.contentOf(tagSelector("meta", attr("name", "twitter:player:width")))
	}

	playerHeight := doc.contentOf(tagSelector("meta", attr("property", "twitter:player:height")))
	if playerHeight == "" {
		playerHeight = doc.contentOf(tagSelector("meta", attr("name", "twitter:player:height")))
	}

	result := &Result{
		Icon:      pointer("https://www.amazon.com/favicon.ico"),
		Player:    Player{Allow: []string{}},
		Sitename:  pointer("Amazon"),
		Sensitive: false,
	}

	switch twitterCard {
	case "summary_large_image":
		result.ThumbnailStyle = pointer("summary_large_image")
	case "summary":
		result.ThumbnailStyle = pointer("summary")
	}

	if title != "" {
		result.Title = pointer(trim(title))
	}
	if description != "" {
		result.Description = pointer(trim(description))
	}
	if thumbnail != "" {
		result.Thumbnail = pointer(trim(thumbnail))
	}
	if playerURL != "" {
		result.Player.URL = pointer(playerURL)
		result.Player.Allow = []string{"fullscreen", "encrypted-media"}
	}
	if playerWidth != "" {
		if width, ok := parseInt(playerWidth); ok {
			result.Player.Width = &width
		}
	}
	if playerHeight != "" {
		if height, ok := parseInt(playerHeight); ok {
			result.Player.Height = &height
		}
	}

	return result, nil
}

// testBluesky tells whether the page is a page of the site of Bluesky.
func testBluesky(target *url.URL) bool {
	return target.Hostname() == "bsky.app"
}

// summarizeBluesky reads the page of the site of Bluesky.
//
// The upstream plugin reads the page in the way the general reader reads it,
// and it keeps the language of the caller as it is, even when the general
// reader would let it go.
func summarizeBluesky(ctx context.Context, f *fetcher, target *url.URL, opts Options) (*Result, error) {
	page, body, err := f.scraping(ctx, target.String(), opts.Lang)
	if err != nil {
		return nil, err
	}

	doc := parseDocument(body)
	return parseGeneral(ctx, f, target, doc, page)
}

// testWikipedia tells whether the page is a page of the encyclopedia.
func testWikipedia(target *url.URL) bool {
	if target.Hostname() == "" {
		return false
	}
	return strings.HasSuffix(target.Hostname(), ".wikipedia.org")
}

// summarizeWikipedia reads the page of the encyclopedia.
//
// The upstream plugin asks the encyclopedia for the text of the page and it
// holds no player and no picture of the page.
func summarizeWikipedia(ctx context.Context, f *fetcher, target *url.URL, _ Options) (*Result, error) {
	lang := ""
	if target.Host != "" {
		lang = strings.Split(target.Host, ".")[0]
	}

	title := ""
	if target.Path != "" {
		parts := strings.Split(target.Path, "/")
		if len(parts) > 2 {
			title = parts[2]
		}
	}

	address := "https://" + lang + ".wikipedia.org/w/api.php?format=json&action=query&prop=extracts&exintro=&explaintext=&titles=" + url.QueryEscape(title)

	res, err := f.get(ctx, address, anyAccept)
	if err != nil {
		return nil, err
	}

	var body struct {
		Query *struct {
			Pages *orderedObject `json:"pages"`
		} `json:"query"`
	}
	if err := json.Unmarshal(res.Body, &body); err != nil {
		return nil, errors.New("urlpreview: the answer of the encyclopedia is not a summary")
	}
	if body.Query == nil || body.Query.Pages == nil || len(body.Query.Pages.keys) == 0 {
		return nil, errors.New("urlpreview: fetch failed")
	}

	var page struct {
		Title   string `json:"title"`
		Extract string `json:"extract"`
	}
	if err := json.Unmarshal(body.Query.Pages.values[body.Query.Pages.keys[0]], &page); err != nil {
		return nil, errors.New("urlpreview: fetch failed")
	}

	result := &Result{
		Icon:           pointer("https://wikipedia.org/static/favicon/wikipedia.ico"),
		Thumbnail:      pointer("https://wikipedia.org/static/images/project-logos/" + lang + "wiki.png"),
		ThumbnailStyle: pointer("summary"),
		Player:         Player{Allow: []string{}},
		Sitename:       pointer("Wikipedia"),
		Sensitive:      false,
	}

	if page.Title != "" {
		result.Title = pointer(page.Title)
	}
	if page.Extract != "" {
		result.Description = pointer(clip(page.Extract, 300))
	}

	return result, nil
}

// testBranchioDeeplinks tells whether the page is a link of the site of
// Branchio.
func testBranchioDeeplinks(target *url.URL) bool {
	host := target.Hostname()
	if host == "spotify.link" {
		return true
	}

	suffix := ".app.link"
	if !strings.HasSuffix(host, suffix) {
		return false
	}

	name := strings.TrimSuffix(host, suffix)
	if name == "" {
		return false
	}
	for _, c := range name {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// summarizeBranchioDeeplinks reads the page of a link of the site of Branchio.
//
// The upstream plugin asks the site for the page of the web and not the one of
// the application of it.
func summarizeBranchioDeeplinks(ctx context.Context, f *fetcher, target *url.URL, opts Options) (*Result, error) {
	page := *target
	if page.RawQuery == "" {
		page.RawQuery = "%24web_only=true"
	} else {
		page.RawQuery += "&%24web_only=true"
	}

	return general(ctx, f, &page, opts)
}

// pointer holds the address of a value.
func pointer(value string) *string {
	return &value
}

// orderedObject is an object of a JSON answer that keeps the order of its
// names.
//
// The upstream library takes the first page of the answer of the encyclopedia,
// and the order of the names of the answer is the order of the pages of it.
type orderedObject struct {
	// keys holds the names of the object in the order of the answer.
	keys []string
	// values holds the value of every name of the object.
	values map[string]json.RawMessage
}

// UnmarshalJSON reads an object of a JSON answer.
func (o *orderedObject) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))

	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return errors.New("urlpreview: the answer holds no object")
	}

	o.keys = nil
	o.values = map[string]json.RawMessage{}

	for decoder.More() {
		nameToken, err := decoder.Token()
		if err != nil {
			return err
		}
		name, ok := nameToken.(string)
		if !ok {
			return errors.New("urlpreview: the answer holds no name")
		}

		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}

		o.keys = append(o.keys, name)
		o.values[name] = value
	}

	_, err = decoder.Token()
	return err
}
