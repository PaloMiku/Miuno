/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package web

import (
	"fmt"
	"html/template"
	"strings"
)

// element is one tag of the head of a document.
//
// The upstream backend writes the tags of the head of the document with the
// library of it, and the port writes them the same way.
type element struct {
	// Name is the name of the tag.
	Name string
	// Attributes holds the attributes of the tag.
	Attributes [][2]string
	// Content is the text of the tag.
	//
	// A tag without a text closes itself.
	Content string
	// Void tells that the tag closes itself.
	Void bool
}

// metaTag writes a meta tag of the head of a document.
//
// The upstream backend writes the meta tags with the attributes `name` or
// `property` and with the content of them.
func metaTag(property, name, content string) element {
	attrs := [][2]string{}
	if property != "" {
		attrs = append(attrs, [2]string{"property", property})
	}
	if name != "" {
		attrs = append(attrs, [2]string{"name", name})
	}
	return element{Name: "meta", Attributes: attrs, Content: content, Void: true}
}

// linkTag writes a link tag of the head of a document.
func linkTag(rel, typ, href string) element {
	attrs := [][2]string{{"rel", rel}}
	if typ != "" {
		attrs = append(attrs, [2]string{"type", typ})
	}
	attrs = append(attrs, [2]string{"href", href})
	return element{Name: "link", Attributes: attrs, Void: true}
}

// String writes the tag as the text of it.
//
// The upstream backend writes the tags of the head of the document with the
// library of it, which escapes the values of them.
func (e element) String() string {
	var out strings.Builder
	out.WriteString("<")
	out.WriteString(e.Name)
	for _, attr := range e.Attributes {
		out.WriteString(" ")
		out.WriteString(attr[0])
		out.WriteString(`="`)
		out.WriteString(template.HTMLEscapeString(attr[1]))
		out.WriteString(`"`)
	}
	out.WriteString(">")
	if !e.Void {
		out.WriteString(template.HTMLEscapeString(e.Content))
		out.WriteString("</")
		out.WriteString(e.Name)
		out.WriteString(">")
	}
	return out.String()
}

// elements writes the given tags as the text of them.
func elements(items []element) template.HTML {
	var out strings.Builder
	for _, item := range items {
		out.WriteString(item.String())
	}
	return template.HTML(out.String())
}

// The description of the page of an account.
//
// The rules are the ones of the upstream UserPage.
//
// Source: packages/backend/src/server/web/views/user.tsx
func userMetaBlock(user map[string]any, profile *profileView, instanceURL string, federationEnabled bool, sub string, links []string) template.HTML {
	var items []element

	if host, _ := user["host"].(string); host != "" || profile.NoCrawle {
		items = append(items, metaTag("", "robots", "noindex"))
	}
	if profile.PreventAiLearning {
		items = append(items, metaTag("", "robots", "noimageai"))
		items = append(items, metaTag("", "robots", "noai"))
	}

	username, _ := user["username"].(string)
	id, _ := user["id"].(string)
	items = append(items, metaTag("", "misskey:user-username", username))
	items = append(items, metaTag("", "misskey:user-id", id))

	// The upstream backend writes the links to the other documents of the
	// account only when the page is the page of the account itself and when
	// the instance federates.
	if sub == "" && federationEnabled {
		if host, _ := user["host"].(string); host == "" {
			items = append(items, linkTag("alternate", "application/activity+json", instanceURL+"/users/"+id))
		}
		if uri, _ := user["uri"].(string); uri != "" {
			items = append(items, linkTag("alternate", "application/activity+json", uri))
		}
		if profile.URL != "" {
			items = append(items, linkTag("alternate", "text/html", profile.URL))
		}
	}

	for _, link := range links {
		items = append(items, linkTag("me", "", link))
	}

	return elements(items)
}

// The links that the account of the instance declares of itself.
//
// The rules are the ones of the upstream UserPage, which takes the fields of
// the profile of the account that hold an address and writes them as the
// links that the account declares of itself.
//
// Source: packages/backend/src/server/web/views/user.tsx
func meLinks(fields []any) []string {
	links := []string{}
	for _, raw := range fields {
		field, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		value, _ := field["value"].(string)
		if value == "" {
			continue
		}
		if !strings.HasPrefix(value, "http:") && !strings.HasPrefix(value, "https:") {
			continue
		}
		links = append(links, value)
	}
	return links
}

// The description of the page of a note.
//
// The rules are the ones of the upstream NotePage.
//
// Source: packages/backend/src/server/web/views/note.tsx
func noteMetaBlock(note map[string]any, profile *profileView, instanceURL string, federationEnabled bool) template.HTML {
	var items []element

	author, _ := note["user"].(map[string]any)
	host, _ := author["host"].(string)
	renoteID, _ := note["renoteId"].(string)

	if host != "" || renoteID != "" || profile.NoCrawle {
		items = append(items, metaTag("", "robots", "noindex"))
	}
	if profile.PreventAiLearning {
		items = append(items, metaTag("", "robots", "noimageai"))
		items = append(items, metaTag("", "robots", "noai"))
	}

	username, _ := author["username"].(string)
	authorID, _ := author["id"].(string)
	noteID, _ := note["id"].(string)

	items = append(items, metaTag("", "misskey:user-username", username))
	items = append(items, metaTag("", "misskey:user-id", authorID))
	items = append(items, metaTag("", "misskey:note-id", noteID))

	if federationEnabled {
		if host == "" {
			noteID, _ := note["id"].(string)
			items = append(items, linkTag("alternate", "application/activity+json", instanceURL+"/notes/"+noteID))
		}
		if uri, _ := note["uri"].(string); uri != "" {
			items = append(items, linkTag("alternate", "application/activity+json", uri))
		}
	}

	return elements(items)
}

// The description of the page of an announcement.
//
// The rules are the ones of the upstream AnnouncementPage, which writes no
// meta tag of the account of the announcement.
//
// Source: packages/backend/src/server/web/views/announcement.tsx
func announcementMetaBlock() template.HTML {
	return elements(nil)
}

// profileView holds the parts of the profile of an account that the pages of
// the instance need.
//
// The upstream backend reads the profile of the account out of the database
// and hands it to the views of the web.
//
// Source: packages/backend/src/models/UserProfile.ts
type profileView struct {
	// NoCrawle tells whether the crawlers may index the account.
	NoCrawle bool
	// PreventAiLearning tells whether the account may be used to train a
	// model.
	PreventAiLearning bool
	// URL is the address of the profile of a remote account.
	URL string
	// Description describes the account.
	Description string
	// Fields are the fields of the profile of the account.
	Fields []any
}

// The tags of the open graph of the page of an account.
//
// The rules are the ones of the upstream UserPage.
//
// Source: packages/backend/src/server/web/views/user.tsx
func userOGBlock(user map[string]any, title, instanceURL string) template.HTML {
	var items []element

	items = append(items, metaTag("og:type", "", "blog"))
	items = append(items, metaTag("og:title", "", title))
	if description, _ := user["description"].(string); description != "" {
		items = append(items, metaTag("og:description", "", description))
	}
	username, _ := user["username"].(string)
	items = append(items, metaTag("og:url", "", instanceURL+"/@"+username))
	avatar, _ := user["avatarUrl"].(string)
	items = append(items, metaTag("og:image", "", avatar))
	items = append(items, metaTag("twitter:card", "", "summary"))

	return elements(items)
}

// The tags of the open graph of the page of a note.
//
// The rules are the ones of the upstream NotePage.
//
// Source: packages/backend/src/server/web/views/note.tsx
func noteOGBlock(note map[string]any, title, summary, instanceURL string) template.HTML {
	var items []element

	author, _ := note["user"].(map[string]any)

	items = append(items, metaTag("og:type", "", "article"))
	items = append(items, metaTag("og:title", "", title))
	items = append(items, metaTag("og:description", "", summary))
	noteID, _ := note["id"].(string)
	items = append(items, metaTag("og:url", "", instanceURL+"/notes/"+noteID))

	videos := []map[string]any{}
	images := []map[string]any{}
	if files, ok := note["files"].([]any); ok {
		for _, raw := range files {
			file, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			typ, _ := file["type"].(string)
			switch {
			case strings.HasPrefix(typ, "video/"):
				videos = append(videos, file)
			case strings.HasPrefix(typ, "image/"):
				images = append(images, file)
			}
		}
	}

	for _, video := range videos {
		url, _ := video["url"].(string)
		items = append(items, metaTag("og:video:url", "", url))
		items = append(items, metaTag("og:video:secure_url", "", url))
		items = append(items, metaTag("og:video:type", "", fmt.Sprintf("%v", video["type"])))
		if thumbnail, _ := video["thumbnailUrl"].(string); thumbnail != "" {
			items = append(items, metaTag("og:video:image", "", thumbnail))
		}
		if width, ok := video["properties"].(map[string]any)["width"]; ok && width != nil {
			items = append(items, metaTag("og:video:width", "", fmt.Sprintf("%v", width)))
		}
		if height, ok := video["properties"].(map[string]any)["height"]; ok && height != nil {
			items = append(items, metaTag("og:video:height", "", fmt.Sprintf("%v", height)))
		}
	}

	if len(images) > 0 {
		items = append(items, metaTag("twitter:card", "", "summary_large_image"))
		for _, image := range images {
			url, _ := image["url"].(string)
			items = append(items, metaTag("og:image", "", url))
			if width, ok := image["properties"].(map[string]any)["width"]; ok && width != nil {
				items = append(items, metaTag("og:image:width", "", fmt.Sprintf("%v", width)))
			}
			if height, ok := image["properties"].(map[string]any)["height"]; ok && height != nil {
				items = append(items, metaTag("og:image:height", "", fmt.Sprintf("%v", height)))
			}
		}
	} else {
		items = append(items, metaTag("twitter:card", "", "summary"))
		avatar, _ := author["avatarUrl"].(string)
		items = append(items, metaTag("og:image", "", avatar))
	}

	return elements(items)
}

// The tags of the open graph of the page of a channel.
//
// The rules are the ones of the upstream ChannelPage.
//
// Source: packages/backend/src/server/web/views/channel.tsx
func channelOGBlock(channel map[string]any, instanceURL string) template.HTML {
	var items []element

	items = append(items, metaTag("og:type", "", "website"))
	name, _ := channel["name"].(string)
	items = append(items, metaTag("og:title", "", name))
	if description, _ := channel["description"].(string); description != "" {
		items = append(items, metaTag("og:description", "", description))
	}
	channelID, _ := channel["id"].(string)
	items = append(items, metaTag("og:url", "", instanceURL+"/channels/"+channelID))

	if banner, _ := channel["bannerUrl"].(string); banner != "" {
		items = append(items, metaTag("og:image", "", banner))
		items = append(items, metaTag("twitter:card", "", "summary"))
	}

	return elements(items)
}

// The tags of the open graph of the page of an announcement.
//
// The rules are the ones of the upstream AnnouncementPage.
//
// Source: packages/backend/src/server/web/views/announcement.tsx
func announcementOGBlock(announcement map[string]any, description, instanceURL string) template.HTML {
	var items []element

	items = append(items, metaTag("og:type", "", "article"))
	title, _ := announcement["title"].(string)
	items = append(items, metaTag("og:title", "", title))
	items = append(items, metaTag("og:description", "", description))
	announcementID, _ := announcement["id"].(string)
	items = append(items, metaTag("og:url", "", instanceURL+"/announcements/"+announcementID))

	if image, _ := announcement["imageUrl"].(string); image != "" {
		items = append(items, metaTag("og:image", "", image))
		items = append(items, metaTag("twitter:card", "", "summary_large_image"))
	}

	return elements(items)
}
