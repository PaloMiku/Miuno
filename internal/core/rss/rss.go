/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package rss reads the feeds of the news of the instance.
//
// The upstream backend reads them with the package rss-parser, which reads the
// feeds of RSS and of Atom and answers with the fields of the feed. The port
// reads them with the tools of the standard library, and it answers with the
// same fields, so that the reader of the frontend of the upstream backend reads
// the same feed here.
package rss

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

// field is one field of a feed or of an item.
//
// The rules are the ones of the fields of the rss-parser of the upstream
// backend.
type field struct {
	// from is the name of the element of the feed.
	from string
	// to is the name of the field of the answer.
	to string
	// snippet tells that the answer holds a summary of the text as well.
	snippet bool
}

// feedFields holds the fields of a feed.
//
// The rules are the ones of the fields of the rss-parser of the upstream
// backend.
var feedFields = []field{
	{from: "author", to: "creator"},
	{from: "dc:publisher", to: "publisher"},
	{from: "dc:creator", to: "creator"},
	{from: "dc:source", to: "source"},
	{from: "dc:title", to: "title"},
	{from: "dc:type", to: "type"},
	{from: "title", to: "title"},
	{from: "description", to: "description"},
	{from: "author", to: "author"},
	{from: "pubDate", to: "pubDate"},
	{from: "webMaster", to: "webMaster"},
	{from: "managingEditor", to: "managingEditor"},
	{from: "generator", to: "generator"},
	{from: "link", to: "link"},
	{from: "language", to: "language"},
	{from: "copyright", to: "copyright"},
	{from: "lastBuildDate", to: "lastBuildDate"},
	{from: "docs", to: "docs"},
	{from: "generator", to: "generator"},
	{from: "ttl", to: "ttl"},
	{from: "rating", to: "rating"},
	{from: "skipHours", to: "skipHours"},
	{from: "skipDays", to: "skipDays"},
}

// itemFields holds the fields of an item.
//
// The rules are the ones of the fields of the rss-parser of the upstream
// backend.
var itemFields = []field{
	{from: "author", to: "creator"},
	{from: "dc:creator", to: "creator"},
	{from: "dc:date", to: "date"},
	{from: "dc:language", to: "language"},
	{from: "dc:rights", to: "rights"},
	{from: "dc:source", to: "source"},
	{from: "dc:title", to: "title"},
	{from: "title", to: "title"},
	{from: "link", to: "link"},
	{from: "pubDate", to: "pubDate"},
	{from: "author", to: "author"},
	{from: "summary", to: "summary"},
	{from: "content:encoded", to: "content:encoded", snippet: true},
	{from: "enclosure", to: "enclosure"},
	{from: "dc:creator", to: "dc:creator"},
	{from: "dc:date", to: "dc:date"},
	{from: "comments", to: "comments"},
}

// podcastFeedFields holds the fields of a feed of a podcast.
//
// The rules are the ones of the fields of the rss-parser of the upstream
// backend.
var podcastFeedFields = []field{
	{from: "itunes:author", to: "author"},
	{from: "itunes:subtitle", to: "subtitle"},
	{from: "itunes:summary", to: "summary"},
	{from: "itunes:explicit", to: "explicit"},
}

// podcastItemFields holds the fields of an item of a podcast.
//
// The rules are the ones of the fields of the rss-parser of the upstream
// backend.
var podcastItemFields = []field{
	{from: "itunes:author", to: "author"},
	{from: "itunes:subtitle", to: "subtitle"},
	{from: "itunes:summary", to: "summary"},
	{from: "itunes:explicit", to: "explicit"},
	{from: "itunes:duration", to: "duration"},
	{from: "itunes:image", to: "image"},
	{from: "itunes:episode", to: "episode"},
	{from: "itunes:image", to: "image"},
	{from: "itunes:season", to: "season"},
	{from: "itunes:keywords", to: "keywords"},
	{from: "itunes:episodeType", to: "episodeType"},
}

// The patterns that remove the markup of a text.
//
// The rules are the ones of the stripHTML of the rss-parser of the upstream
// backend: the blocks of a text become lines, and the rest of the markup
// disappears.
var (
	blockTagPattern = regexp.MustCompile(`([^\n])</?(h|br|p|ul|ol|li|blockquote|section|table|tr|div)(?s:.*?)>([^\n])`)
	tagPattern      = regexp.MustCompile(`<(?s:.*?)>`)
)

// Parse reads a feed out of the contents of a document.
//
// The rules are the ones of the parseString of the rss-parser of the upstream
// backend: the answer holds the fields of the feed in the same way.
func Parse(content []byte) (map[string]any, error) {
	root, err := parseDocument(content)
	if err != nil {
		return nil, err
	}

	switch root.name {
	case "feed":
		return buildAtomFeed(root)
	case "rss":
		version, _ := root.attribute("version")
		switch {
		case strings.HasPrefix(version, "2"):
			return buildRSS2(root), nil
		case strings.Contains(version, "0.9"):
			return buildRSS09(root), nil
		}
	case "rdf:RDF":
		return buildRSS1(root), nil
	}

	return nil, fmt.Errorf("rss: the feed is neither RSS nor Atom")
}

// buildRSS2 reads a feed of RSS of the second version.
//
// The rules are the ones of the buildRSS2 of the rss-parser of the upstream
// backend.
func buildRSS2(feed *element) map[string]any {
	channels := feed.child("channel")
	if len(channels) == 0 {
		return map[string]any{"items": []any{}}
	}
	channel := channels[0]

	out := buildRSS(channel, channel.child("item"))

	// The fields of the podcasts, which the feed declares with the namespace
	// of the podcasts.
	if _, ok := feed.attribute("xmlns:itunes"); ok {
		decorateITunes(out, channel)
	}

	return out
}

// buildRSS09 reads a feed of RSS of the version 0.9.
//
// The rules are the ones of the buildRSS0_9 of the rss-parser of the upstream
// backend.
func buildRSS09(feed *element) map[string]any {
	channels := feed.child("channel")
	if len(channels) == 0 {
		return map[string]any{"items": []any{}}
	}
	channel := channels[0]

	return buildRSS(channel, channel.child("item"))
}

// buildRSS1 reads a feed of RSS of the first version.
//
// The rules are the ones of the buildRSS1 of the rss-parser of the upstream
// backend.
func buildRSS1(feed *element) map[string]any {
	channels := feed.child("channel")
	if len(channels) == 0 {
		return map[string]any{"items": []any{}}
	}
	channel := channels[0]

	return buildRSS(channel, feed.child("item"))
}

// buildRSS reads a feed of RSS.
//
// The rules are the ones of the buildRSS of the rss-parser of the upstream
// backend.
func buildRSS(channel *element, entries []*element) map[string]any {
	feed := map[string]any{"items": []any{}}

	// The address of the feed itself.
	if links := channel.child("atom:link"); len(links) > 0 {
		if href, ok := links[0].attribute("href"); ok {
			feed["feedUrl"] = href
		}
	}

	// The image of the feed.
	if images := channel.child("image"); len(images) > 0 {
		image := images[0]
		if urls := image.child("url"); len(urls) > 0 {
			out := map[string]any{}
			if links := image.child("link"); len(links) > 0 {
				out["link"] = links[0].shape()
			}
			out["url"] = urls[0].shape()
			if titles := image.child("title"); len(titles) > 0 {
				out["title"] = titles[0].shape()
			}
			if widths := image.child("width"); len(widths) > 0 {
				out["width"] = widths[0].shape()
			}
			if heights := image.child("height"); len(heights) > 0 {
				out["height"] = heights[0].shape()
			}
			feed["image"] = out
		}
	}

	// The addresses of the pages of the feed.
	if links := paginationLinks(channel); len(links) > 0 {
		feed["paginationLinks"] = links
	}

	copyFromXML(channel, feed, feedFields)

	items := make([]any, 0, len(entries))
	for _, entry := range entries {
		items = append(items, parseRSSItem(entry))
	}
	feed["items"] = items

	return feed
}

// parseRSSItem reads an item of a feed of RSS.
//
// The rules are the ones of the parseItemRss of the rss-parser of the upstream
// backend.
func parseRSSItem(element *element) map[string]any {
	item := map[string]any{}

	copyFromXML(element, item, itemFields)

	// The file that comes with the item.
	if enclosures := element.child("enclosure"); len(enclosures) > 0 {
		if attributes, ok := enclosures[0].attributes(); ok {
			item["enclosure"] = attributes
		}
	}

	// The content of the item.
	if descriptions := element.child("description"); len(descriptions) > 0 {
		content := getContent(descriptions[0])
		item["content"] = content
		item["contentSnippet"] = getSnippet(content)
	}

	// The identifier of the item.
	if guids := element.child("guid"); len(guids) > 0 {
		item["guid"] = textOrValue(guids[0].shape())
	}

	// The address of the item.
	if about, ok := element.attribute("rdf:about"); ok {
		item["rdf:about"] = about
	}

	// The categories of the item.
	if categories := element.child("category"); len(categories) > 0 {
		list := make([]any, 0, len(categories))
		for _, category := range categories {
			list = append(list, category.shape())
		}
		item["categories"] = list
	}

	setISODate(item)

	return item
}

// buildAtomFeed reads a feed of Atom.
//
// The rules are the ones of the buildAtomFeed of the rss-parser of the upstream
// backend.
func buildAtomFeed(feed *element) (map[string]any, error) {
	out := map[string]any{"items": []any{}}

	if links := feed.child("link"); len(links) > 0 {
		if link, ok := getLink(links, "alternate", 0); ok {
			out["link"] = link
		}
		if link, ok := getLink(links, "self", 1); ok {
			out["feedUrl"] = link
		}
	}

	if titles := feed.child("title"); len(titles) > 0 {
		title := titleOf(titles[0])
		if text, ok := title.(string); ok {
			if text != "" {
				out["title"] = text
			}
		} else {
			out["title"] = title
		}
	}

	if updated := feed.child("updated"); len(updated) > 0 {
		out["lastBuildDate"] = updated[0].shape()
	}

	entries := feed.child("entry")
	items := make([]any, 0, len(entries))
	for _, entry := range entries {
		item, err := parseAtomItem(entry)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	out["items"] = items

	return out, nil
}

// parseAtomItem reads an item of a feed of Atom.
//
// The rules are the ones of the parseItemAtom of the rss-parser of the upstream
// backend.
func parseAtomItem(entry *element) (map[string]any, error) {
	item := map[string]any{}

	if titles := entry.child("title"); len(titles) > 0 {
		title := titleOf(titles[0])
		if text, ok := title.(string); ok {
			if text != "" {
				item["title"] = text
			}
		} else {
			item["title"] = title
		}
	}

	if links := entry.child("link"); len(links) > 0 {
		if link, ok := getLink(links, "alternate", 0); ok {
			item["link"] = link
		}
	}

	if published := entry.child("published"); len(published) > 0 {
		if text, ok := published[0].shape().(string); ok && text != "" {
			moment, err := parseMoment(text)
			if err != nil {
				// The runtime of the upstream backend ends the reading of the
				// whole feed when a moment of it may not be read.
				return nil, fmt.Errorf("rss: read the moment %q: %w", text, err)
			}
			item["pubDate"] = moment.UTC().Format(isoLayout)
		}
	}
	if _, ok := item["pubDate"]; !ok {
		if updated := entry.child("updated"); len(updated) > 0 {
			if text, ok := updated[0].shape().(string); ok && text != "" {
				moment, err := parseMoment(text)
				if err != nil {
					return nil, fmt.Errorf("rss: read the moment %q: %w", text, err)
				}
				item["pubDate"] = moment.UTC().Format(isoLayout)
			}
		}
	}

	if authors := entry.child("author"); len(authors) > 0 {
		if names := authors[0].child("name"); len(names) > 0 {
			item["author"] = names[0].shape()
		}
	}

	if contents := entry.child("content"); len(contents) > 0 {
		content := getContent(contents[0])
		item["content"] = content
		item["contentSnippet"] = getSnippet(content)
	}

	if summaries := entry.child("summary"); len(summaries) > 0 {
		item["summary"] = getContent(summaries[0])
	}

	if ids := entry.child("id"); len(ids) > 0 {
		item["id"] = ids[0].shape()
	}

	setISODate(item)

	return item, nil
}

// decorateITunes reads the fields of a podcast.
//
// The rules are the ones of the decorateItunes of the rss-parser of the upstream
// backend.
func decorateITunes(feed map[string]any, channel *element) {
	podcast := map[string]any{}

	// The owner of the podcast.
	if owners := channel.child("itunes:owner"); len(owners) > 0 {
		out := map[string]any{}
		if names := owners[0].child("itunes:name"); len(names) > 0 {
			out["name"] = names[0].shape()
		}
		if emails := owners[0].child("itunes:email"); len(emails) > 0 {
			out["email"] = emails[0].shape()
		}
		podcast["owner"] = out
	}

	// The image of the podcast.
	if images := channel.child("itunes:image"); len(images) > 0 {
		if href, ok := images[0].attribute("href"); ok && href != "" {
			podcast["image"] = href
		}
	}

	// The categories of the podcast.
	if categories := channel.child("itunes:category"); len(categories) > 0 {
		names := []any{}
		withSubs := []any{}
		for _, category := range categories {
			out := map[string]any{}
			name, ok := category.attribute("text")
			if ok {
				out["name"] = name
				names = append(names, name)
			} else {
				names = append(names, nil)
			}

			subs := []any{}
			for _, child := range category.child("itunes:category") {
				entry := map[string]any{}
				if name, ok := child.attribute("text"); ok {
					entry["name"] = name
				}
				subs = append(subs, entry)
			}
			if len(subs) == 0 {
				out["subs"] = nil
			} else {
				out["subs"] = subs
			}

			withSubs = append(withSubs, out)
		}
		podcast["categories"] = names
		podcast["categoriesWithSubs"] = withSubs
	}

	// The words of the podcast.
	if keywords := channel.child("itunes:keywords"); len(keywords) > 0 {
		if len(keywords) > 1 {
			list := make([]any, 0, len(keywords))
			for _, keyword := range keywords {
				if name, ok := keyword.attribute("text"); ok {
					list = append(list, name)
				} else {
					list = append(list, nil)
				}
			}
			podcast["keywords"] = list
		} else {
			value := keywords[0].shape()
			if element, ok := value.(map[string]any); ok {
				if inner, ok := element["_"].(string); ok {
					value = inner
				}
			}
			switch v := value.(type) {
			case map[string]any:
				if attributes, ok := v["$"].(map[string]string); ok {
					if text, ok := attributes["text"]; ok && text != "" {
						podcast["keywords"] = strings.Split(text, ",")
					}
				}
			case string:
				podcast["keywords"] = strings.Split(v, ",")
			}
		}
	}

	copyFromXML(channel, podcast, podcastFeedFields)

	// The fields of the items of the podcast.
	source := channel.child("item")
	if items, ok := feed["items"].([]any); ok {
		for index, item := range items {
			entry, ok := item.(map[string]any)
			if !ok {
				continue
			}
			out := map[string]any{}
			if index < len(source) {
				copyFromXML(source[index], out, podcastItemFields)
				if images := source[index].child("itunes:image"); len(images) > 0 {
					if href, ok := images[0].attribute("href"); ok {
						out["image"] = href
					}
				}
			}
			entry["itunes"] = out
		}
	}

	feed["itunes"] = podcast
}

// paginationLinks reads the addresses of the pages of a feed.
//
// The rules are the ones of the generatePaginationLinks of the rss-parser of the
// upstream backend.
func paginationLinks(channel *element) map[string]string {
	out := map[string]string{}

	for _, link := range channel.child("atom:link") {
		rel, ok := link.attribute("rel")
		if !ok {
			continue
		}
		switch rel {
		case "self", "first", "next", "prev", "last":
			href, _ := link.attribute("href")
			out[rel] = href
		}
	}

	return out
}

// getLink returns the address of a link of a relation.
//
// The rules are the ones of the getLink of the rss-parser of the upstream
// backend: the link of the relation wins, and the link at the place of the
// fallback wins otherwise.
func getLink(links []*element, rel string, fallback int) (string, bool) {
	for _, link := range links {
		if relation, ok := link.attribute("rel"); ok && relation == rel {
			href, _ := link.attribute("href")
			return href, true
		}
	}
	if fallback < len(links) {
		href, ok := links[fallback].attribute("href")
		if ok {
			return href, true
		}
	}
	return "", false
}

// copyFromXML copies the fields of an element into the answer.
//
// The rules are the ones of the copyFromXML of the rss-parser of the upstream
// backend: the first element of a name wins, and the text of an element wins
// over its children.
func copyFromXML(source *element, dest map[string]any, fields []field) {
	for _, f := range fields {
		children := source.child(f.from)
		if len(children) == 0 {
			continue
		}

		value := children[0].shape()
		if text, ok := textOfValue(value); ok {
			value = text
		}
		dest[f.to] = value

		if f.snippet {
			if text, ok := value.(string); ok && text != "" {
				dest[f.to+"Snippet"] = getSnippet(text)
			}
		}
	}
}

// getContent renders the content of an element.
//
// The rules are the ones of the getContent of the rss-parser of the upstream
// backend: the text of the element is the content, and an element that holds
// other elements is rendered as the markup of them.
func getContent(value *element) string {
	shape := value.shape()
	if element, ok := shape.(map[string]any); ok {
		if text, ok := element["_"].(string); ok {
			return text
		}
		return value.markup("div")
	}
	text, _ := shape.(string)
	return text
}

// getSnippet renders the summary of a text.
//
// The rules are the ones of the getSnippet of the rss-parser of the upstream
// backend: the markup disappears and the entities of the text become the
// characters of them.
func getSnippet(text string) string {
	return strings.TrimSpace(html.UnescapeString(stripHTML(text)))
}

// stripHTML removes the markup of a text.
//
// The rules are the ones of the stripHTML of the rss-parser of the upstream
// backend: the blocks of a text become lines, and the rest of the markup
// disappears.
func stripHTML(text string) string {
	text = blockTagPattern.ReplaceAllString(text, "$1\n$3")
	return tagPattern.ReplaceAllString(text, "")
}

// setISODate adds the moment of an item to the answer.
//
// The rules are the ones of the setISODate of the rss-parser of the upstream
// backend: the moment is the one of the date of the item, and a date that may
// not be read is left out.
func setISODate(item map[string]any) {
	date, _ := item["pubDate"].(string)
	if date == "" {
		date, _ = item["date"].(string)
	}
	if date == "" {
		return
	}

	moment, err := parseMoment(strings.TrimSpace(date))
	if err != nil {
		return
	}
	item["isoDate"] = moment.UTC().Format(isoLayout)
}

// isoLayout is the form of a moment that the answer of the port holds.
//
// The rules are the ones of the toISOString of the runtime of the upstream
// backend, which always writes the milliseconds of the moment.
const isoLayout = "2006-01-02T15:04:05.000Z"

// textOfValue returns the text of a shape when it holds one.
//
// The rules are the ones of the copyFromXML of the rss-parser of the upstream
// backend: the text of an element wins over its children.
func textOfValue(value any) (string, bool) {
	element, ok := value.(map[string]any)
	if !ok {
		return "", false
	}
	text, ok := element["_"].(string)
	return text, ok
}

// textOrValue returns the text of a shape when it holds a text that is not
// empty.
//
// The rules are the ones of the parseItemRss of the rss-parser of the upstream
// backend, which keeps the shape of an element when its text is empty.
func textOrValue(value any) any {
	if text, ok := textOfValue(value); ok && text != "" {
		return text
	}
	return value
}

// titleOf returns the title of an element.
//
// The rules are the ones of the buildAtomFeed and of the parseItemAtom of the
// rss-parser of the upstream backend.
func titleOf(value *element) any {
	shape := value.shape()
	if text, ok := textOfValue(shape); ok && text != "" {
		return text
	}
	return shape
}
