/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package urlpreview

import (
	"context"
	"encoding/json"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// languagePattern is the pattern of the languages that the upstream library
// accepts.
//
// The upstream library sends the language of the caller to the server only
// when it is a list of the languages of the standard of the web.
var languagePattern = regexp.MustCompile(`^[\w-]+(\s*,\s*[\w-]+)*$`)

// The powers a frame may be given.
var safePermissions = map[string]bool{
	"autoplay":           true,
	"clipboard-write":    true,
	"fullscreen":         true,
	"encrypted-media":    true,
	"picture-in-picture": true,
	"web-share":          true,
}

// The powers the upstream library takes away from a frame.
var ignoredPermissions = map[string]bool{
	"gyroscope":     true,
	"accelerometer": true,
}

// general reads a page of the web and answers the summary of it.
//
// The upstream library reads the page with the parser of the documents of the
// web and looks for the tags that the standard of the web knows.
func general(ctx context.Context, f *fetcher, target *url.URL, opts Options) (*Result, error) {
	lang := opts.Lang
	if lang != "" && !languagePattern.MatchString(lang) {
		lang = ""
	}

	page, body, err := f.scraping(ctx, target.String(), lang)
	if err != nil {
		return nil, err
	}

	doc := parseDocument(body)
	return parseGeneral(ctx, f, target, doc, page)
}

// parseGeneral reads the summary of a page.
//
// The rules are the ones of the parseGeneral of the upstream library.
func parseGeneral(ctx context.Context, f *fetcher, target *url.URL, doc *document, page *response) (*Result, error) {
	twitterCard := doc.contentOf(tagSelector("meta", attr("name", "twitter:card")))
	if twitterCard == "" {
		twitterCard = doc.contentOf(tagSelector("meta", attr("property", "twitter:card")))
	}

	title := doc.contentOf(tagSelector("meta", attr("property", "og:title")))
	if title == "" {
		title = doc.contentOf(tagSelector("meta", attr("name", "twitter:title")))
	}
	if title == "" {
		title = doc.contentOf(tagSelector("meta", attr("property", "twitter:title")))
	}
	if title == "" {
		title = text(doc.find(tagSelector("title")))
	}
	title = clip(decode(title), 100)

	image := doc.contentOf(tagSelector("meta", attr("property", "og:image")))
	if image == "" {
		image = doc.contentOf(tagSelector("meta", attr("name", "twitter:image")))
	}
	if image == "" {
		image = doc.contentOf(tagSelector("meta", attr("property", "twitter:image")))
	}
	if image == "" {
		image = attributeOf(doc.find(tagSelector("link", attr("rel", "image_src"))), "href")
	}
	if image == "" {
		image = attributeOf(doc.find(tagSelector("link", attr("rel", "apple-touch-icon"))), "href")
	}
	if image == "" {
		image = attributeOf(doc.find(tagSelector("link", attr("rel", "apple-touch-icon image_src"))), "href")
	}

	var thumbnail *string
	if image != "" {
		resolved, err := target.Parse(image)
		if err != nil {
			return nil, err
		}
		href := resolved.String()
		thumbnail = &href
	}

	var thumbnailStyle *string
	switch twitterCard {
	case "summary_large_image":
		style := "summary_large_image"
		thumbnailStyle = &style
	case "summary":
		style := "summary"
		thumbnailStyle = &style
	}

	playerURL := ""
	if twitterCard != "summary_large_image" {
		playerURL = doc.contentOf(tagSelector("meta", attr("name", "twitter:player")))
	}
	if playerURL == "" && twitterCard != "summary_large_image" {
		playerURL = doc.contentOf(tagSelector("meta", attr("property", "twitter:player")))
	}
	if playerURL == "" {
		playerURL = doc.contentOf(tagSelector("meta", attr("property", "og:video")))
	}
	if playerURL == "" {
		playerURL = doc.contentOf(tagSelector("meta", attr("property", "og:video:secure_url")))
	}
	if playerURL == "" {
		playerURL = doc.contentOf(tagSelector("meta", attr("property", "og:video:url")))
	}

	playerWidth := doc.contentOf(tagSelector("meta", attr("name", "twitter:player:width")))
	if playerWidth == "" {
		playerWidth = doc.contentOf(tagSelector("meta", attr("property", "twitter:player:width")))
	}
	if playerWidth == "" {
		playerWidth = doc.contentOf(tagSelector("meta", attr("property", "og:video:width")))
	}

	playerHeight := doc.contentOf(tagSelector("meta", attr("name", "twitter:player:height")))
	if playerHeight == "" {
		playerHeight = doc.contentOf(tagSelector("meta", attr("property", "twitter:player:height")))
	}
	if playerHeight == "" {
		playerHeight = doc.contentOf(tagSelector("meta", attr("property", "og:video:height")))
	}

	description := doc.contentOf(tagSelector("meta", attr("property", "og:description")))
	if description == "" {
		description = doc.contentOf(tagSelector("meta", attr("name", "twitter:description")))
	}
	if description == "" {
		description = doc.contentOf(tagSelector("meta", attr("property", "twitter:description")))
	}
	if description == "" {
		description = doc.contentOf(tagSelector("meta", attr("name", "description")))
	}

	var descriptionValue *string
	if description != "" {
		clipped := clip(decode(description), 300)
		descriptionValue = &clipped
	}

	if descriptionValue != nil && *descriptionValue == title {
		descriptionValue = nil
	}

	siteName := doc.contentOf(tagSelector("meta", attr("property", "og:site_name")))
	if siteName == "" {
		siteName = doc.contentOf(tagSelector("meta", attr("name", "application-name")))
	}
	if siteName == "" {
		siteName = target.Host
	}
	siteName = decode(siteName)

	favicon := attributeOf(doc.find(tagSelector("link", attr("rel", "shortcut icon"))), "href")
	if favicon == "" {
		favicon = attributeOf(doc.find(tagSelector("link", attr("rel", "icon"))), "href")
	}
	if favicon == "" {
		favicon = "/favicon.ico"
	}

	activityPub := attributeOf(doc.find(tagSelector("link",
		attr("rel", "alternate"), attr("type", "application/activity+json"))), "href")

	fediverseCreator := doc.contentOf(tagSelector("meta", attr("name", "fediverse:creator")))

	sensitive := doc.contentOf(tagSelector("meta", attr("property", "mixi:content-rating"))) == "1" ||
		strings.EqualFold(page.Header.Get("Rating"), "adult") ||
		strings.EqualFold(page.Header.Get("Rating"), "RTA-5042-1996-1400-1577-RTA") ||
		doc.contentOf(tagSelector("meta", attr("name", "rating"))) == "adult" ||
		strings.EqualFold(doc.contentOf(tagSelector("meta", attr("name", "rating"))), "RTA-5042-1996-1400-1577-RTA")

	icon, err := findIcon(ctx, f, target, favicon)
	if err != nil {
		return nil, err
	}

	player, err := oEmbedPlayer(ctx, f, doc, target)
	if err != nil {
		return nil, err
	}
	if player == nil {
		player = &Player{
			Allow: []string{"autoplay", "encrypted-media", "fullscreen"},
		}
		if playerURL != "" {
			url := playerURL
			player.URL = &url
		}
		if width, ok := parseInt(playerWidth); ok {
			player.Width = &width
		}
		if height, ok := parseInt(playerHeight); ok {
			player.Height = &height
		}
	}

	title = cleanupTitle(title, siteName)
	if title == "" {
		title = siteName
	}

	result := &Result{
		ThumbnailStyle:   thumbnailStyle,
		Player:           *player,
		Sensitive:        sensitive,
		ActivityPub:      nil,
		FediverseCreator: nil,
	}

	if title != "" {
		result.Title = &title
	}
	if icon != "" {
		result.Icon = &icon
	}
	if descriptionValue != nil {
		result.Description = descriptionValue
	}
	result.Thumbnail = thumbnail
	if siteName != "" {
		result.Sitename = &siteName
	}
	if activityPub != "" {
		result.ActivityPub = &activityPub
	}
	if fediverseCreator != "" {
		result.FediverseCreator = &fediverseCreator
	}

	return result, nil
}

// findIcon reads the icon of the site of a page.
//
// The upstream library asks the server for the icon and it keeps it only when
// the server has it.
func findIcon(ctx context.Context, f *fetcher, target *url.URL, favicon string) (string, error) {
	resolved, err := target.Parse(favicon)
	if err != nil {
		return "", nil
	}

	if _, err := f.head(ctx, resolved.String()); err != nil {
		return "", nil
	}
	return resolved.String(), nil
}

// oEmbedPlayer reads the player of a page from the address of the oEmbed that
// it declares.
//
// The upstream library looks for the link of the oEmbed of the page, reads it,
// and it accepts the player only when the page of the oEmbed holds a frame
// that may be shown.
func oEmbedPlayer(ctx context.Context, f *fetcher, doc *document, pageURL *url.URL) (*Player, error) {
	href, ok := attribute(doc.find(tagSelector("link", attr("type", "application/json+oembed"))), "href")
	if !ok || href == "" {
		return nil, nil
	}

	target, err := pageURL.Parse(href)
	if err != nil {
		return nil, nil
	}

	res, err := f.get(ctx, target.String(), anyAccept)
	if err != nil {
		return nil, nil
	}

	var body struct {
		Version string          `json:"version"`
		Type    string          `json:"type"`
		HTML    string          `json:"html"`
		Width   json.RawMessage `json:"width"`
		Height  json.RawMessage `json:"height"`
	}
	if err := json.Unmarshal(res.Body, &body); err != nil {
		return nil, nil
	}

	if body.Version != "1.0" || (body.Type != "rich" && body.Type != "video") {
		return nil, nil
	}
	if !strings.HasPrefix(body.HTML, "<iframe ") || !strings.HasSuffix(body.HTML, "</iframe>") {
		return nil, nil
	}

	frames := parseDocument(body.HTML).findAll(tagSelector("iframe"))
	if len(frames) != 1 {
		return nil, nil
	}
	frame := frames[0]

	if parentsOf(frame) != 2 {
		return nil, nil
	}

	src, ok := attribute(frame, "src")
	if !ok || src == "" {
		return nil, nil
	}
	parsed, err := url.Parse(src)
	if err != nil || parsed.Scheme != "https" {
		return nil, nil
	}

	player := &Player{URL: &src, Allow: []string{}}

	widthText, hasWidth := attribute(frame, "width")
	if width, ok := oEmbedSize(widthText, hasWidth, body.Width); ok {
		player.Width = &width
	}
	heightText, hasHeight := attribute(frame, "height")
	if height, ok := oEmbedSize(heightText, hasHeight, body.Height); ok {
		if height > 1024 {
			height = 1024
		}
		player.Height = &height
	}

	allow, _ := attribute(frame, "allow")
	player.Allow = splitPermissions(allow)
	if value, ok := attribute(frame, "allowfullscreen"); ok && value == "" {
		player.Allow = append(player.Allow, "fullscreen")
	}

	for _, permission := range player.Allow {
		if !safePermissions[permission] {
			return nil, nil
		}
	}

	return player, nil
}

// oEmbedSize reads the size of a frame of a page of an oEmbed.
//
// The upstream library reads the size of the frame of the page and falls back
// to the size that the oEmbed names when the frame has no such attribute.
func oEmbedSize(attribute string, ok bool, raw json.RawMessage) (int, bool) {
	text := attribute
	if !ok {
		text = rawText(raw)
		if raw == nil {
			return 0, false
		}
	}

	value, valid := number(text)
	if !valid || math.IsNaN(value) {
		return 0, false
	}
	return int(math.Trunc(value)), true
}

// rawText reads the text of a value of a JSON answer.
func rawText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}

	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return ""
	}

	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		if typed {
			return "true"
		}
		return "false"
	default:
		return ""
	}
}

// parentsOf counts the ancestors of an element.
//
// The upstream library accepts a frame of a page of an oEmbed only when it has
// two of them, which are the body of the page and the page itself. The
// document of the page is not one of them, the way the library of the
// selectors of the upstream project leaves it out.
func parentsOf(n *html.Node) int {
	count := 0
	for parent := n.Parent; parent != nil && parent.Type != html.DocumentNode; parent = parent.Parent {
		count++
	}
	return count
}

// splitPermissions reads the powers of a frame.
//
// The upstream library splits the value of the attribute on the semicolons and
// it lets the spaces around them go.
func splitPermissions(value string) []string {
	parts := strings.Split(value, ";")
	permissions := make([]string, 0, len(parts))

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if ignoredPermissions[part] {
			continue
		}
		permissions = append(permissions, part)
	}
	return permissions
}
