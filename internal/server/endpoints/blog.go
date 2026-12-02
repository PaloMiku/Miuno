/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/blog"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the blog endpoints.
//
// The blog is a feature of the port, so the identifiers are the ones the port
// names rather than the ones the upstream backend declares.
const (
	errIDNoSuchBlogPost      = "6d1b2a3c-4e5f-4a6b-8c7d-9e0f1a2b3c4d"
	errIDNoSuchBlogAuthor    = "7e2c3b4d-5f6a-4b7c-9d8e-0f1a2b3c4d5e"
	errIDBlogVersionConflict = "8f3d4c5e-6a7b-4c8d-ae9f-1a2b3c4d5e6f"
	errIDBlogTitleRequired   = "904e5d6f-7b8c-4d9e-bfa0-2b3c4d5e6f70"
	errIDBlogContentRequired = "a15f6e70-8c9d-4eaf-80b1-3c4d5e6f7081"
	errIDBlogNotPublished    = "b2607081-9dae-4fb0-91c2-4d5e6f708192"
	errIDBlogInvalidInput    = "c3718192-aebf-40c1-a2d3-5e6f708192a3"
)

func newBlogError(message, code, id string, status int) *apierr.APIError {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: status,
	}
}

// newBlogErrorOf maps the errors of the domain to the answers of the API.
func newBlogErrorOf(err error) error {
	switch {
	case errors.Is(err, note.ErrContainsProhibitedWords):
		return noteCreateError(err)
	case errors.Is(err, blog.ErrNoSuchPost):
		return newBlogError("No such blog post.", "NO_SUCH_BLOG_POST", errIDNoSuchBlogPost, http.StatusNotFound)
	case errors.Is(err, blog.ErrNoSuchAuthor):
		return newBlogError("No such blog author.", "NO_SUCH_BLOG_AUTHOR", errIDNoSuchBlogAuthor, http.StatusNotFound)
	case errors.Is(err, blog.ErrVersionConflict):
		return newBlogError("The post changed since the version of this save.", "BLOG_VERSION_CONFLICT", errIDBlogVersionConflict, http.StatusConflict)
	case errors.Is(err, blog.ErrTitleRequired):
		return newBlogError("A published post needs a title.", "BLOG_TITLE_REQUIRED", errIDBlogTitleRequired, http.StatusBadRequest)
	case errors.Is(err, blog.ErrContentRequired):
		return newBlogError("A published post needs a body.", "BLOG_CONTENT_REQUIRED", errIDBlogContentRequired, http.StatusBadRequest)
	case errors.Is(err, blog.ErrNotPublished):
		return newBlogError("Only a published post may be pinned.", "BLOG_NOT_PUBLISHED", errIDBlogNotPublished, http.StatusBadRequest)
	case errors.Is(err, blog.ErrInvalidInput):
		return newBlogError(strings.TrimPrefix(err.Error(), blog.ErrInvalidInput.Error()+": "), "INVALID_BLOG_INPUT", errIDBlogInvalidInput, http.StatusBadRequest)
	default:
		return err
	}
}

// miunoBlogPostCreate writes a new draft of the caller.
func miunoBlogPostCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	cover, err := blogCoverParam(req.Params)
	if err != nil {
		return nil, err
	}
	tags, err := blogTagsParam(req.Params)
	if err != nil {
		return nil, err
	}

	post, err := req.Deps.Blog.Create(ctx, me.ID, blog.CreateOptions{
		Title:      blogTextParam(req.Params, "title"),
		Summary:    blogTextParam(req.Params, "summary"),
		Content:    blogTextParam(req.Params, "content"),
		CoverURL:   cover,
		Visibility: blogTextParam(req.Params, "visibility"),
		Tags:       tags,
	})
	if err != nil {
		return nil, newBlogErrorOf(err)
	}

	return packBlogPost(ctx, req, post, true)
}

// miunoBlogPostUpdate writes a whole article of the caller.
func miunoBlogPostUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	postID, err := requiredIDParam(req.Params, "postId")
	if err != nil {
		return nil, err
	}

	cover, err := blogCoverOptionalParam(req.Params)
	if err != nil {
		return nil, err
	}
	tags, err := blogTagsParam(req.Params)
	if err != nil {
		return nil, err
	}

	post, err := req.Deps.Blog.Update(ctx, me.ID, postID, blog.UpdateOptions{
		Title:      blogTextParam(req.Params, "title"),
		Summary:    blogTextParam(req.Params, "summary"),
		Content:    blogTextParam(req.Params, "content"),
		CoverURL:   cover,
		Visibility: blogTextParam(req.Params, "visibility"),
		Tags:       tags,
		Version:    blogIntParam(req.Params, "version"),
	})
	if err != nil {
		return nil, newBlogErrorOf(err)
	}

	return packBlogPost(ctx, req, post, true)
}

// miunoBlogPostDelete takes an article away.
func miunoBlogPostDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	postID, err := requiredIDParam(req.Params, "postId")
	if err != nil {
		return nil, err
	}

	if err := req.Deps.Blog.Delete(ctx, me.ID, postID); err != nil {
		return nil, newBlogErrorOf(err)
	}
	return nil, nil
}

// miunoBlogPostShow answers one article.
//
// The reader may be anonymous: a published article is read by anyone, and an
// article of another state is read by its author alone, which the service
// decides.
func miunoBlogPostShow(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}
	viewerID := ""
	if me != nil {
		viewerID = me.ID
	}

	var post *blog.Post
	if raw := strings.TrimSpace(blogTextParam(req.Params, "postId")); raw != "" {
		post, err = req.Deps.Blog.FindVisibleByID(ctx, raw, viewerID)
	} else if slug := strings.TrimSpace(blogTextParam(req.Params, "slug")); slug != "" {
		post, err = req.Deps.Blog.FindVisibleBySlug(ctx, slug, viewerID)
	} else {
		return nil, apierr.NewInvalidParam()
	}
	if err != nil {
		return nil, newBlogErrorOf(err)
	}

	return packBlogPost(ctx, req, post, true)
}

// miunoBlogPostList answers a page of the feeds of the blog.
func miunoBlogPostList(ctx context.Context, req *api.Request) (any, error) {
	tab := strings.TrimSpace(blogTextParam(req.Params, "tab"))
	if tab == "" {
		tab = "featured"
	}

	limit := blogPageLimit(req.Params)
	opts := blog.ListOptions{
		Tag:      blogTextParam(req.Params, "tag"),
		Query:    blogTextParam(req.Params, "query"),
		AuthorID: blogTextParam(req.Params, "authorId"),
		Limit:    limit,
		Offset:   blogPageOffset(req.Params),
	}

	var posts []blog.Post
	var err error

	switch tab {
	case "featured":
		posts, err = req.Deps.Blog.ListPublished(ctx, opts)
	case "following":
		me, currentErr := requireUser(ctx, req)
		if currentErr != nil {
			return nil, currentErr
		}
		posts, err = req.Deps.Blog.ListFollowing(ctx, me.ID, opts)
	case "mine":
		me, currentErr := requireUser(ctx, req)
		if currentErr != nil {
			return nil, currentErr
		}
		posts, err = req.Deps.Blog.ListMine(ctx, me.ID, strings.TrimSpace(blogTextParam(req.Params, "state")), opts.Query, opts.Limit, opts.Offset)
	default:
		return nil, apierr.NewInvalidParam()
	}
	if err != nil {
		return nil, newBlogErrorOf(err)
	}

	items, err := packBlogPosts(ctx, req, posts, false)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"posts": items,
		// One more row than the page would mean another page. The query
		// asks for the page alone, so the answer tells whether the page is
		// full rather than whether a row follows it: a reader of a full page
		// that reached the end asks once more for an empty one.
		"hasMore": len(posts) >= opts.Limit && opts.Limit > 0,
	}, nil
}

// miunoBlogPostMine answers a page of the articles of the caller, drafts
// included.
func miunoBlogPostMine(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	posts, err := req.Deps.Blog.ListMine(
		ctx,
		me.ID,
		strings.TrimSpace(blogTextParam(req.Params, "state")),
		blogTextParam(req.Params, "query"),
		blogPageLimit(req.Params),
		blogPageOffset(req.Params),
	)
	if err != nil {
		return nil, newBlogErrorOf(err)
	}

	items, err := packBlogPosts(ctx, req, posts, false)
	if err != nil {
		return nil, err
	}
	return map[string]any{"posts": items}, nil
}

// miunoBlogPostPublish publishes an article of the caller.
func miunoBlogPostPublish(ctx context.Context, req *api.Request) (any, error) {
	return blogChangeOfCaller(ctx, req, req.Deps.Blog.Publish)
}

// miunoBlogPostUnpublish returns an article of the caller to the drafts.
func miunoBlogPostUnpublish(ctx context.Context, req *api.Request) (any, error) {
	return blogChangeOfCaller(ctx, req, req.Deps.Blog.Unpublish)
}

// miunoBlogPostArchive archives an article of the caller.
func miunoBlogPostArchive(ctx context.Context, req *api.Request) (any, error) {
	return blogChangeOfCaller(ctx, req, req.Deps.Blog.Archive)
}

// blogChangeOfCaller runs a change of the state of an article of the caller.
func blogChangeOfCaller(
	ctx context.Context,
	req *api.Request,
	change func(context.Context, string, string) (*blog.Post, error),
) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	postID, err := requiredIDParam(req.Params, "postId")
	if err != nil {
		return nil, err
	}
	post, err := change(ctx, me.ID, postID)
	if err != nil {
		return nil, newBlogErrorOf(err)
	}
	return packBlogPost(ctx, req, post, true)
}

// miunoBlogPostPin sets or clears the pin of an article of the caller.
func miunoBlogPostPin(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	postID, err := requiredIDParam(req.Params, "postId")
	if err != nil {
		return nil, err
	}
	pinned, err := boolParam(req.Params, "pinned")
	if err != nil {
		return nil, err
	}
	want := true
	if pinned != nil {
		want = *pinned
	}

	post, err := req.Deps.Blog.Pin(ctx, me.ID, postID, want)
	if err != nil {
		return nil, newBlogErrorOf(err)
	}
	return packBlogPost(ctx, req, post, true)
}

// miunoBlogAuthor answers the blog space of an account.
func miunoBlogAuthor(ctx context.Context, req *api.Request) (any, error) {
	service := req.Deps.Blog

	var author *blog.Author
	var err error
	if userID := strings.TrimSpace(blogTextParam(req.Params, "userId")); userID != "" {
		author, err = service.AuthorOfID(ctx, userID)
	} else if username := strings.TrimSpace(blogTextParam(req.Params, "username")); username != "" {
		author, err = service.AuthorOfUsername(ctx, username)
	} else {
		return nil, apierr.NewInvalidParam()
	}
	if err != nil {
		return nil, newBlogErrorOf(err)
	}

	count, err := service.CountOfAuthor(ctx, author.ID)
	if err != nil {
		return nil, err
	}
	pinned, err := service.PinnedOfAuthor(ctx, author.ID)
	if err != nil {
		return nil, err
	}

	var pinnedPost any
	if pinned != nil {
		pinnedPost, err = packBlogPost(ctx, req, pinned, false)
		if err != nil {
			return nil, err
		}
	}

	return map[string]any{
		"user":       packBlogAuthor(author),
		"postCount":  count,
		"pinnedPost": pinnedPost,
	}, nil
}

// miunoBlogTags answers the tags of the public blog or of one author.
func miunoBlogTags(ctx context.Context, req *api.Request) (any, error) {
	limit := blogIntParam(req.Params, "limit")
	service := req.Deps.Blog

	var tags []blog.Tag
	var err error
	if authorID := strings.TrimSpace(blogTextParam(req.Params, "authorId")); authorID != "" {
		tags, err = service.TagsOfAuthor(ctx, authorID, limit)
	} else {
		tags, err = service.TagsPublic(ctx, limit)
	}
	if err != nil {
		return nil, newBlogErrorOf(err)
	}

	out := make([]any, 0, len(tags))
	for _, tag := range tags {
		out = append(out, map[string]any{"tag": tag.Tag, "count": tag.Count})
	}
	return out, nil
}

// packBlogPost writes an article for the client.
//
// The content is written only for the calls that open one article: a card of
// a list reads the summary, and sending the bodies of a page of a list would
// send a document that the card does not draw.
func packBlogPost(ctx context.Context, req *api.Request, post *blog.Post, withContent bool) (map[string]any, error) {
	author, err := req.Deps.Blog.AuthorOfID(ctx, post.UserID)
	if err != nil {
		return nil, err
	}

	packed := map[string]any{
		"id":             post.ID,
		"userId":         post.UserID,
		"slug":           post.Slug,
		"title":          post.Title,
		"summary":        post.Summary,
		"coverUrl":       post.CoverURL,
		"remoteUrl":      post.RemoteURL,
		"visibility":     post.Visibility,
		"state":          post.State,
		"tags":           post.Tags,
		"pinned":         post.Pinned,
		"readingMinutes": post.ReadingMinutes,
		"version":        post.ContentVersion,
		"publishedAt":    timeJSON(post.PublishedAt),
		"createdAt":      post.CreatedAt.UTC().Format(timeRFC3339),
		"updatedAt":      post.UpdatedAt.UTC().Format(timeRFC3339),
		"author":         packBlogAuthor(author),
	}
	if withContent {
		packed["content"] = post.Content
	}
	return packed, nil
}

// packBlogPosts writes a page of articles, with the author of each of them
// read once.
func packBlogPosts(ctx context.Context, req *api.Request, posts []blog.Post, withContent bool) ([]any, error) {
	out := make([]any, 0, len(posts))
	cache := map[string]*blog.Author{}

	for i := range posts {
		post := &posts[i]
		author, ok := cache[post.UserID]
		if !ok {
			var err error
			author, err = req.Deps.Blog.AuthorOfID(ctx, post.UserID)
			if err != nil {
				return nil, err
			}
			cache[post.UserID] = author
		}

		packed := map[string]any{
			"id":             post.ID,
			"userId":         post.UserID,
			"slug":           post.Slug,
			"title":          post.Title,
			"summary":        post.Summary,
			"coverUrl":       post.CoverURL,
			"remoteUrl":      post.RemoteURL,
			"visibility":     post.Visibility,
			"state":          post.State,
			"tags":           post.Tags,
			"pinned":         post.Pinned,
			"readingMinutes": post.ReadingMinutes,
			"version":        post.ContentVersion,
			"publishedAt":    timeJSON(post.PublishedAt),
			"createdAt":      post.CreatedAt.UTC().Format(timeRFC3339),
			"updatedAt":      post.UpdatedAt.UTC().Format(timeRFC3339),
			"author":         packBlogAuthor(author),
		}
		if withContent {
			packed["content"] = post.Content
		}
		out = append(out, packed)
	}
	return out, nil
}

func packBlogAuthor(author *blog.Author) map[string]any {
	return map[string]any{
		"id":          author.ID,
		"username":    author.Username,
		"name":        author.Name,
		"host":        author.Host,
		"avatarUrl":   author.AvatarURL,
		"description": author.Description,
	}
}

// timeRFC3339 is the shape of a moment in the answer of the blog.
const timeRFC3339 = "2006-01-02T15:04:05.000Z07:00"

func timeJSON(moment *time.Time) any {
	if moment == nil {
		return nil
	}
	return moment.UTC().Format(timeRFC3339)
}

// The readers of the parameters of the blog.

// blogTextParam answers a text parameter, and it holds nothing when the
// caller named none.
func blogTextParam(params api.Params, name string) string {
	raw, present := params[name]
	if !present || raw == nil {
		return ""
	}
	value, ok := raw.(string)
	if !ok {
		return ""
	}
	return value
}

// blogIntParam answers a number parameter, and it holds zero when the caller
// named none.
func blogIntParam(params api.Params, name string) int {
	raw, present := params[name]
	if !present || raw == nil {
		return 0
	}
	switch value := raw.(type) {
	case float64:
		return int(value)
	case int:
		return value
	case int64:
		return int(value)
	case string:
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return 0
		}
		return parsed
	}
	return 0
}

// blogPageLimit answers the number of the articles of a page.
func blogPageLimit(params api.Params) int {
	limit := blogIntParam(params, "limit")
	if limit <= 0 {
		return 20
	}
	if limit > 50 {
		return 50
	}
	return limit
}

// blogPageOffset answers the number of the articles a page skips.
func blogPageOffset(params api.Params) int {
	offset := blogIntParam(params, "offset")
	if offset < 0 {
		return 0
	}
	return offset
}

// blogTagsParam answers the tags of a write.
func blogTagsParam(params api.Params) ([]string, error) {
	raw, present := params["tags"]
	if !present || raw == nil {
		return nil, nil
	}
	switch value := raw.(type) {
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			text, ok := item.(string)
			if !ok {
				return nil, apierr.NewInvalidParam()
			}
			out = append(out, text)
		}
		return out, nil
	case []string:
		return value, nil
	}
	return nil, apierr.NewInvalidParam()
}

// blogCoverParam answers the cover of a new article.
func blogCoverParam(params api.Params) (string, error) {
	raw, present := params["coverUrl"]
	if !present || raw == nil {
		return "", nil
	}
	value, ok := raw.(string)
	if !ok {
		return "", apierr.NewInvalidParam()
	}
	return value, nil
}

// blogCoverOptionalParam answers the cover of a write, and tells whether the
// caller named one.
func blogCoverOptionalParam(params api.Params) (blog.OptionalString, error) {
	raw, present := params["coverUrl"]
	if !present {
		return blog.OptionalString{}, nil
	}
	if raw == nil {
		return blog.OptionalString{Given: true}, nil
	}
	value, ok := raw.(string)
	if !ok {
		return blog.OptionalString{}, apierr.NewInvalidParam()
	}
	return blog.OptionalString{Given: true, Value: &value}, nil
}
