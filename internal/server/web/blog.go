/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package web

import (
	"context"
	"encoding/xml"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/blog"
)

const (
	blogAuthorPath   = "/labs/blog/author/"
	blogPostPath     = "/labs/blog/post/"
	blogFeedSuffix   = "/feed.atom"
	blogAtomType     = "application/atom+xml"
	blogFeedPageSize = 20
)

func (s *Service) serveBlogAuthorPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	author, err := s.blogAuthorForVisitor(ctx, r.PathValue("username"))
	if errors.Is(err, blog.ErrNoSuchAuthor) {
		s.renderBase(w, r, true)
		return
	}
	if err != nil {
		s.blogPageError(w, "read the blog author", err)
		return
	}

	page, err := s.page(ctx)
	if err != nil {
		s.blogPageError(w, "prepare the blog author page", err)
		return
	}
	page.Title = blogAuthorName(author) + " | " + page.Data.InstanceName
	authorURL := s.instanceURL() + blogAuthorPath + url.PathEscape(author.Username)
	page.MetaBlock = elements([]element{linkTag("alternate", blogAtomType, authorURL+blogFeedSuffix)})
	s.writeBlogPage(w, r, page)
}

func (s *Service) serveBlogPostPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if s.deps == nil || s.deps.Blog == nil {
		s.renderBase(w, r, true)
		return
	}
	post, err := s.deps.Blog.FindVisibleBySlug(ctx, r.PathValue("slug"), "")
	if errors.Is(err, blog.ErrNoSuchPost) {
		s.renderBase(w, r, true)
		return
	}
	if err != nil {
		s.blogPageError(w, "read the blog article", err)
		return
	}
	if post.Visibility != blog.VisibilityPublic {
		s.renderBase(w, r, true)
		return
	}

	settings, err := s.settings(ctx)
	if err != nil {
		s.blogPageError(w, "read the visibility of the instance", err)
		return
	}
	author, err := s.deps.Blog.AuthorOfID(ctx, post.UserID)
	if errors.Is(err, blog.ErrNoSuchAuthor) {
		s.renderBase(w, r, true)
		return
	}
	if err != nil {
		s.blogPageError(w, "read the blog article author", err)
		return
	}
	remote := author.Host != nil && *author.Host != ""
	if settings.UGCVisibilityForVisitor == "none" || (settings.UGCVisibilityForVisitor == "local" && remote) {
		s.renderBase(w, r, true)
		return
	}

	profile, err := s.deps.Users.Profile(ctx, author.ID)
	if err != nil {
		s.blogPageError(w, "read the profile of the blog author", err)
		return
	}
	page, err := s.page(ctx)
	if err != nil {
		s.blogPageError(w, "prepare the blog article page", err)
		return
	}

	page.Title = post.Title + " | " + page.Data.InstanceName
	page.Desc = post.Summary
	page.HasDesc = true
	page.NoScriptSummary = post.Summary
	page.Noindex = remote
	if profile != nil {
		page.Noindex = page.Noindex || profile.NoCrawle
		s.writeRobots(w, &profileView{PreventAiLearning: profile.PreventAiLearning})
	}

	postURL := s.instanceURL() + blogPostPath + url.PathEscape(post.Slug)
	page.MetaBlock = elements([]element{linkTag("canonical", "", postURL)})
	page.OGBlock, page.StructuredData, err = blogPostMetadata(post, author, postURL, s.instanceURL())
	if err != nil {
		s.blogPageError(w, "render the metadata of the blog article", err)
		return
	}
	s.writeBlogPage(w, r, page)
}

func (s *Service) serveBlogAuthorFeed(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if s.deps == nil || s.deps.Blog == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	author, err := s.blogAuthorForVisitor(ctx, r.PathValue("username"))
	if errors.Is(err, blog.ErrNoSuchAuthor) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.blogPageError(w, "read the blog author", err)
		return
	}

	posts, err := s.deps.Blog.ListPublished(ctx, blog.ListOptions{AuthorID: author.ID, Limit: blogFeedPageSize})
	if err != nil {
		s.blogPageError(w, "list the articles of the blog author", err)
		return
	}
	body, err := xml.Marshal(blogFeed(s.instanceURL(), author, posts))
	if err != nil {
		s.blogPageError(w, "render the Atom feed", err)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", blogAtomType+"; charset=utf-8")
	if _, err := w.Write(append([]byte(xml.Header), body...)); err != nil {
		s.describeError("write the Atom feed", err)
	}
}

func (s *Service) blogAuthorForVisitor(ctx context.Context, username string) (*blog.Author, error) {
	if s.deps == nil || s.deps.Blog == nil {
		return nil, blog.ErrNoSuchAuthor
	}
	settings, err := s.settings(ctx)
	if err != nil {
		return nil, err
	}
	if settings.UGCVisibilityForVisitor == "none" {
		return nil, blog.ErrNoSuchAuthor
	}
	return s.deps.Blog.AuthorOfUsername(ctx, username)
}

func (s *Service) writeBlogPage(w http.ResponseWriter, r *http.Request, page Page) {
	body, err := render("base", page)
	if err != nil {
		s.blogPageError(w, "render the blog page", err)
		return
	}
	s.writeBaseHTML(w, r, body)
}

func (s *Service) blogPageError(w http.ResponseWriter, message string, err error) {
	s.describeError(message, err)
	w.WriteHeader(http.StatusInternalServerError)
}

func blogAuthorName(author *blog.Author) string {
	if author.Name != nil && *author.Name != "" {
		return *author.Name
	}
	return author.Username
}

type atomFeed struct {
	XMLName xml.Name    `xml:"feed"`
	XMLNS   string      `xml:"xmlns,attr"`
	ID      string      `xml:"id"`
	Title   string      `xml:"title"`
	Updated time.Time   `xml:"updated"`
	Links   []atomLink  `xml:"link"`
	Author  atomAuthor  `xml:"author"`
	Entries []atomEntry `xml:"entry"`
}

type atomAuthor struct {
	Name string `xml:"name"`
	URI  string `xml:"uri"`
}

type atomEntry struct {
	ID        string     `xml:"id"`
	Title     string     `xml:"title"`
	Updated   time.Time  `xml:"updated"`
	Published *time.Time `xml:"published,omitempty"`
	Link      atomLink   `xml:"link"`
	Summary   string     `xml:"summary,omitempty"`
}

type atomLink struct {
	Rel  string `xml:"rel,attr"`
	Href string `xml:"href,attr"`
}

func blogFeed(instanceURL string, author *blog.Author, posts []blog.Post) atomFeed {
	authorURL := instanceURL + blogAuthorPath + url.PathEscape(author.Username)
	feedURL := authorURL + blogFeedSuffix
	name := blogAuthorName(author)
	feed := atomFeed{
		XMLNS: "http://www.w3.org/2005/Atom", ID: feedURL, Title: name,
		Updated: time.Unix(0, 0).UTC(),
		Links:   []atomLink{{Rel: "self", Href: feedURL}, {Rel: "alternate", Href: authorURL}},
		Author:  atomAuthor{Name: name, URI: authorURL},
	}
	for _, post := range posts {
		postURL := instanceURL + blogPostPath + url.PathEscape(post.Slug)
		updated := post.UpdatedAt.UTC()
		if updated.After(feed.Updated) {
			feed.Updated = updated
		}
		feed.Entries = append(feed.Entries, atomEntry{
			ID: postURL, Title: post.Title, Summary: post.Summary,
			Updated: updated, Published: post.PublishedAt,
			Link: atomLink{Rel: "alternate", Href: postURL},
		})
	}
	return feed
}

func blogPostMetadata(post *blog.Post, author *blog.Author, postURL, instanceURL string) (template.HTML, template.JS, error) {
	items := []element{
		blogShareTag("property", "og:type", "article"),
		blogShareTag("property", "og:url", postURL),
		blogShareTag("property", "og:title", post.Title),
		blogShareTag("property", "og:description", post.Summary),
	}
	data := map[string]any{
		"@context": "https://schema.org", "@type": "BlogPosting",
		"url": postURL, "headline": post.Title, "description": post.Summary,
		"author":       map[string]string{"@type": "Person", "name": blogAuthorName(author)},
		"dateModified": post.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if post.PublishedAt != nil {
		published := post.PublishedAt.UTC().Format(time.RFC3339)
		items = append(items, blogShareTag("property", "article:published_time", published))
		data["datePublished"] = published
	}
	card := "summary"
	if post.CoverURL != nil {
		cover := *post.CoverURL
		if strings.HasPrefix(cover, "/") {
			cover = instanceURL + cover
		}
		items = append(items, blogShareTag("property", "og:image", cover))
		data["image"] = cover
		card = "summary_large_image"
	}
	items = append(items, blogShareTag("name", "twitter:card", card))
	structured, err := clientContext(data)
	return elements(items), structured, err
}

func blogShareTag(attribute, name, content string) element {
	return element{Name: "meta", Attributes: [][2]string{{attribute, name}, {"content", content}}, Void: true}
}
