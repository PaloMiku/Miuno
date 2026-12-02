/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/blog"
	"golang.org/x/net/html"
)

// BlogArticleURI identifies one publication, including republications after a withdrawal.
func (r *Renderer) BlogArticleURI(post *blog.Post) string {
	if post == nil || post.PublishedAt == nil {
		return ""
	}
	return r.InstanceURL + "/ap/blog/" + post.ID + "/" + strconv.FormatInt(post.PublishedAt.UnixMicro(), 10)
}

// RenderBlogArticle renders the sanitized body and audience of a published blog post.
func (r *Renderer) RenderBlogArticle(post *blog.Post) IObject {
	id := r.BlogArticleURI(post)
	if id == "" {
		return nil
	}
	actor := r.userURI(post.UserID)
	page := r.InstanceURL + "/labs/blog/post/" + url.PathEscape(post.Slug)
	to, cc := []any{PublicCollection}, []any{actor + "/followers"}
	if post.Visibility == blog.VisibilityUnlisted {
		to, cc = cc, to
	}
	tags := make([]any, 0, len(post.Tags))
	for _, tag := range post.Tags {
		tags = append(tags, r.RenderHashtag(tag))
	}
	document := IObject{
		"id": id, "type": "Article", "attributedTo": actor, "url": page,
		"name": post.Title, "summary": post.Summary,
		"content":   AbsoluteBlogHTML(post.Content, page),
		"published": post.PublishedAt.UTC().Format(time.RFC3339Nano),
		"updated":   post.UpdatedAt.UTC().Format(time.RFC3339Nano),
		"to":        to, "cc": cc, "tag": tags,
	}
	if post.CoverURL != nil && *post.CoverURL != "" {
		document["image"] = IObject{"type": "Image", "url": absoluteBlogURL(*post.CoverURL, page)}
	}
	return document
}

// RenderBlogCreate gives the publication a stable Create activity.
func (r *Renderer) RenderBlogCreate(post *blog.Post) IObject {
	document := r.RenderBlogArticle(post)
	if document == nil {
		return nil
	}
	return IObject{
		"id": r.BlogArticleURI(post) + "/activity", "type": "Create",
		"actor": document["attributedTo"], "object": document,
		"published": document["published"], "to": document["to"], "cc": document["cc"],
	}
}

func absoluteBlogURL(address, page string) string {
	base, err := url.Parse(page)
	if err != nil {
		return address
	}
	reference, err := url.Parse(address)
	if err != nil {
		return address
	}
	return base.ResolveReference(reference).String()
}

// AbsoluteBlogHTML resolves relative links against the article's source page.
func AbsoluteBlogHTML(body, page string) string {
	tokenizer := html.NewTokenizer(strings.NewReader(body))
	var result strings.Builder
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			if tokenizer.Err() == io.EOF {
				return result.String()
			}
			return body
		case html.StartTagToken, html.SelfClosingTagToken:
			token := tokenizer.Token()
			for i := range token.Attr {
				attr := &token.Attr[i]
				if (token.Data == "a" && attr.Key == "href") || (token.Data == "img" && attr.Key == "src") {
					attr.Val = absoluteBlogURL(attr.Val, page)
				}
			}
			result.WriteString(token.String())
		default:
			result.Write(tokenizer.Raw())
		}
	}
}
