/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package blog keeps the articles of Miuno Blog.
//
// A blog post is an article of one account. The article has a title, a
// summary, a body, an optional cover, tags and a state, and the state is the
// one of a draft, a published article or an archived article. A published
// article is public or unlisted: an unlisted article is not listed by the
// feeds of the blog, and anyone who holds its address still reads it. The
// unlisted state is not a lock; a draft and an archived article are read by
// their author alone.
//
// Posts use an independent model, and published posts can be exchanged as
// ActivityPub Articles. The HTML body passes through this package's sanitizer.
package blog

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The states of a post.
const (
	StateDraft     = "draft"
	StatePublished = "published"
	StateArchived  = "archived"
)

// The visibilities of a published post.
const (
	// VisibilityPublic lists the post in the feeds of the blog.
	VisibilityPublic = "public"
	// VisibilityUnlisted keeps the post out of the feeds. The post is still
	// read by anyone who holds its address.
	VisibilityUnlisted = "unlisted"
)

// The errors of the domain of the blog.
var (
	// ErrNoSuchPost is returned when there is no post the caller may see.
	ErrNoSuchPost = errors.New("blog: no such post")
	// ErrNoSuchAuthor is returned when there is no blog author of the name.
	ErrNoSuchAuthor = errors.New("blog: no such author")
	// ErrVersionConflict is returned when an autosave names a body version
	// that the post no longer has.
	ErrVersionConflict = errors.New("blog: the post changed since the version of the write")
	// ErrInvalidInput is returned when a field of a write may not be stored.
	ErrInvalidInput = errors.New("blog: invalid input")
	// ErrTitleRequired is returned when a post is published without a title.
	ErrTitleRequired = errors.New("blog: a published post needs a title")
	// ErrContentRequired is returned when a post is published without a body.
	ErrContentRequired = errors.New("blog: a published post needs a body")
	// ErrNotPublished is returned when an article that is not published is
	// pinned.
	ErrNotPublished = errors.New("blog: only a published post may be pinned")
)

// The limits of the fields of a post.
const (
	maxTitle      = 256
	maxSummary    = 1024
	maxContent    = 500 * 1024
	maxCoverURL   = 1024
	maxTags       = 10
	maxTagLength  = 32
	maxQuery      = 100
	maxPageSize   = 50
	slugSuffixLen = 8
)

// OptionalString tells a value the caller named and may be nothing apart from
// one the caller did not name.
//
// A cover is the one field of a write that may be taken away: a caller that
// does not name one keeps the cover of the post, and a caller that names
// nothing takes it away. The flag tells the two apart.
type OptionalString struct {
	Given bool
	Value *string
}

// Post is one article of the blog.
type Post struct {
	ID             string
	UserID         string
	Slug           string
	Title          string
	Summary        string
	Content        string
	CoverURL       *string
	Visibility     string
	State          string
	Tags           []string
	Pinned         bool
	ReadingMinutes int
	ContentVersion int
	PublishedAt    *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	RemoteURL      *string
	OutboxID       *string `json:"-"`
	timelineNoteID *string
}

// Author is the account behind a blog space.
type Author struct {
	ID          string
	Username    string
	Name        *string
	Host        *string
	AvatarURL   *string
	Description *string
}

// Tag is one tag of the blog with the number of the articles that carry it.
type Tag struct {
	Tag   string
	Count int
}

// CreateOptions describes a new article.
type CreateOptions struct {
	Title      string
	Summary    string
	Content    string
	CoverURL   string
	Visibility string
	Tags       []string
}

// UpdateOptions describes a whole write of an article.
//
// The write replaces the fields of the article; a field that the writer left
// out is written as the empty value of it. The version is the body version
// the writer read, and a version of zero asks the service to read the current
// one first.
type UpdateOptions struct {
	Title      string
	Summary    string
	Content    string
	CoverURL   OptionalString
	Visibility string
	Tags       []string
	Version    int
}

// ListOptions describes a page of the public feeds.
type ListOptions struct {
	// Tag narrows the page to the articles that carry the tag.
	Tag string
	// Query narrows the page to the articles whose title or summary holds
	// the words.
	Query string
	// AuthorID narrows the page to the articles of one account.
	AuthorID string
	// Limit is the number of the articles of the page.
	Limit int
	// Offset is the number of the articles that the page skips.
	Offset int
}

// Service keeps the articles of the blog.
type Service struct {
	pool        *db.Pool
	queries     *sqlc.Queries
	federation  bool
	notes       articleAnnouncements
	instanceURL string
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, federation ...bool) *Service {
	return &Service{pool: pool, queries: queries, federation: len(federation) > 0 && federation[0]}
}

// IsState reports whether the name is a state of a post.
func IsState(name string) bool {
	return name == StateDraft || name == StatePublished || name == StateArchived
}

// IsVisibility reports whether the name is a visibility of a post.
func IsVisibility(name string) bool {
	return name == VisibilityPublic || name == VisibilityUnlisted
}

// Create writes a new article as a draft.
func (s *Service) Create(ctx context.Context, userID string, opts CreateOptions) (*Post, error) {
	title, err := cleanTitle(opts.Title)
	if err != nil {
		return nil, err
	}
	summary, err := cleanSummary(opts.Summary)
	if err != nil {
		return nil, err
	}
	content, err := cleanContent(opts.Content)
	if err != nil {
		return nil, err
	}
	visibility, err := cleanVisibility(opts.Visibility)
	if err != nil {
		return nil, err
	}
	coverURL, err := cleanCoverURL(opts.CoverURL)
	if err != nil {
		return nil, err
	}
	tags, err := cleanTags(opts.Tags)
	if err != nil {
		return nil, err
	}

	now := sqlc.Now()
	id := mid.AID(now.Time)
	if summary == "" {
		summary = summaryOf(content)
	}

	row, err := s.queries.BlogPostCreate(ctx, sqlc.BlogPostCreateParams{
		ID:             id,
		UserID:         userID,
		Slug:           slugOf(title, id),
		Title:          title,
		Summary:        summary,
		Content:        content,
		CoverURL:       coverURL,
		Visibility:     visibility,
		Tags:           tags,
		ReadingMinutes: int32(readingMinutesOf(content)),
		Now:            now,
	})
	if err != nil {
		return nil, fmt.Errorf("blog: write the article: %w", err)
	}
	return postOf(row), nil
}

// Update writes the fields of an article.
//
// Only the author of the article writes it. The body version of the write is
// the fence of the autosave: a write against a version that the article no
// longer has is refused, so a slow save of an editor cannot put an old body
// on top of a newer one.
func (s *Service) Update(ctx context.Context, userID, postID string, opts UpdateOptions) (*Post, error) {
	title, err := cleanTitle(opts.Title)
	if err != nil {
		return nil, err
	}
	summary, err := cleanSummary(opts.Summary)
	if err != nil {
		return nil, err
	}
	content, err := cleanContent(opts.Content)
	if err != nil {
		return nil, err
	}
	visibility, err := cleanVisibility(opts.Visibility)
	if err != nil {
		return nil, err
	}
	tags, err := cleanTags(opts.Tags)
	if err != nil {
		return nil, err
	}

	if summary == "" {
		summary = summaryOf(content)
	}
	var out *Post
	var effect func(context.Context)
	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		current, err := lockedPost(ctx, q, userID, postID)
		if err != nil {
			return err
		}
		if current.State == StatePublished {
			if title == "" {
				return ErrTitleRequired
			}
			if textOfHTML(content) == "" {
				return ErrContentRequired
			}
		}
		coverURL := current.CoverURL
		if opts.CoverURL.Given {
			coverURL = nil
			if opts.CoverURL.Value != nil {
				coverURL, err = cleanCoverURL(*opts.CoverURL.Value)
				if err != nil {
					return err
				}
			}
		}
		version := opts.Version
		if version <= 0 {
			version = current.ContentVersion
		}
		if version > math.MaxInt32 {
			return invalidInput("the version of the article is too large")
		}
		row, err := q.BlogPostUpdate(ctx, sqlc.BlogPostUpdateParams{
			Title: title, Summary: summary, Content: content, CoverURL: coverURL,
			Visibility: visibility, Tags: tags, ReadingMinutes: int32(readingMinutesOf(content)),
			Now: sqlc.Now(), ID: postID, UserID: userID, Version: int32(version),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrVersionConflict
		}
		if err != nil {
			return fmt.Errorf("blog: write the changes of the article: %w", err)
		}
		out = postOf(row)
		effect, err = s.syncTimeline(ctx, q, current, out)
		if err != nil {
			return err
		}
		if current.State == StatePublished {
			return s.recordFederationEvent(ctx, q, "Update", out, current.Visibility)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	announceTimelineChange(ctx, effect)
	return out, nil
}

// Delete takes an article away.
func (s *Service) Delete(ctx context.Context, userID, postID string) error {
	var effect func(context.Context)
	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		post, err := lockedPost(ctx, q, userID, postID)
		if err != nil {
			return err
		}
		effect, err = s.syncTimeline(ctx, q, post, nil)
		if err != nil {
			return err
		}
		if _, err := q.BlogPostDelete(ctx, sqlc.BlogPostDeleteParams{ID: postID, UserID: userID}); err != nil {
			return fmt.Errorf("blog: take the article away: %w", err)
		}
		if post.State == StatePublished {
			return s.recordFederationEvent(ctx, q, "Delete", post, "")
		}
		return nil
	})
	if err == nil {
		announceTimelineChange(ctx, effect)
	}
	return err
}

// FindByID answers the article of the identifier, whatever its state.
//
// The caller of this method decides who may read the article; the endpoint
// uses FindVisibleByID for a reader who is not its author.
func (s *Service) FindByID(ctx context.Context, postID string) (*Post, error) {
	row, err := s.queries.BlogPostShowByID(ctx, postID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSuchPost
	}
	if err != nil {
		return nil, fmt.Errorf("blog: read the article: %w", err)
	}
	return postOf(row), nil
}

// FindBySlug answers the article of its address, whatever its state.
func (s *Service) FindBySlug(ctx context.Context, slug string) (*Post, error) {
	row, err := s.queries.BlogPostShowBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSuchPost
	}
	if err != nil {
		return nil, fmt.Errorf("blog: read the article by its address: %w", err)
	}
	return postOf(row), nil
}

// FindVisibleByID answers an article that the viewer may read.
//
// A published article is read by anyone, unlisted or not. An article of
// another state is read by its author alone, and the answer to a viewer who
// is not the author is the answer for an article that does not exist, so that
// the state of a draft is not told to a stranger.
func (s *Service) FindVisibleByID(ctx context.Context, postID, viewerID string) (*Post, error) {
	post, err := s.FindByID(ctx, postID)
	if err != nil {
		return nil, err
	}
	if !visibleTo(post, viewerID) {
		return nil, ErrNoSuchPost
	}
	if err := s.visibleAuthor(ctx, post); err != nil {
		return nil, err
	}
	return post, nil
}

// FindVisibleBySlug answers an article of an address that the viewer may read.
func (s *Service) FindVisibleBySlug(ctx context.Context, slug, viewerID string) (*Post, error) {
	post, err := s.FindBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if !visibleTo(post, viewerID) {
		return nil, ErrNoSuchPost
	}
	if err := s.visibleAuthor(ctx, post); err != nil {
		return nil, err
	}
	return post, nil
}

func (s *Service) visibleAuthor(ctx context.Context, post *Post) error {
	_, err := s.AuthorOfID(ctx, post.UserID)
	if errors.Is(err, ErrNoSuchAuthor) {
		return ErrNoSuchPost
	}
	return err
}

// visibleTo reports whether the viewer reads the article.
func visibleTo(post *Post, viewerID string) bool {
	if post.State == StatePublished {
		return true
	}
	return viewerID != "" && viewerID == post.UserID
}

// Publish publishes an article.
//
// Publishing after a withdrawal gives the article a new publication identity.
// Repeating the operation on an already published article does nothing.
func (s *Service) Publish(ctx context.Context, userID, postID string) (*Post, error) {
	var out *Post
	var effect func(context.Context)
	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		post, err := lockedPost(ctx, q, userID, postID)
		if err != nil {
			return err
		}
		if strings.TrimSpace(post.Title) == "" {
			return ErrTitleRequired
		}
		if textOfHTML(post.Content) == "" {
			return ErrContentRequired
		}
		if post.State == StatePublished {
			out = post
			return nil
		}
		now := sqlc.Now()
		outboxID := mid.AID(now.Time)
		row, err := q.BlogPostPublish(ctx, sqlc.BlogPostPublishParams{Now: now, OutboxID: &outboxID, ID: postID, UserID: userID})
		if err != nil {
			return fmt.Errorf("blog: publish the article: %w", err)
		}
		out = postOf(row)
		effect, err = s.syncTimeline(ctx, q, post, out)
		if err != nil {
			return err
		}
		return s.recordFederationEvent(ctx, q, "Create", out, "")
	})
	if err != nil {
		return nil, err
	}
	announceTimelineChange(ctx, effect)
	return out, nil
}

// Unpublish returns an article to the drafts.
//
// The address of the article stays, and the article stops answering it to a
// reader who is not its author: the moment of the publication is cleared, so
// the next publication is a new entry of the feed.
func (s *Service) Unpublish(ctx context.Context, userID, postID string) (*Post, error) {
	return s.withdraw(ctx, userID, postID, StateDraft)
}

// Archive keeps an article away from the feeds and from its readers.
func (s *Service) Archive(ctx context.Context, userID, postID string) (*Post, error) {
	return s.withdraw(ctx, userID, postID, StateArchived)
}

func (s *Service) withdraw(ctx context.Context, userID, postID, state string) (*Post, error) {
	var out *Post
	var effect func(context.Context)
	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		post, err := lockedPost(ctx, q, userID, postID)
		if err != nil {
			return err
		}
		if post.State == state {
			out = post
			return nil
		}
		var row sqlc.BlogPost
		if state == StateDraft {
			row, err = q.BlogPostUnpublish(ctx, sqlc.BlogPostUnpublishParams{Now: sqlc.Now(), ID: postID, UserID: userID})
		} else {
			row, err = q.BlogPostArchive(ctx, sqlc.BlogPostArchiveParams{Now: sqlc.Now(), ID: postID, UserID: userID})
		}
		if err != nil {
			return fmt.Errorf("blog: withdraw the article: %w", err)
		}
		out = postOf(row)
		effect, err = s.syncTimeline(ctx, q, post, out)
		if err != nil {
			return err
		}
		if post.State == StatePublished {
			return s.recordFederationEvent(ctx, q, "Delete", post, "")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	announceTimelineChange(ctx, effect)
	return out, nil
}

// Pin sets the pin of a published article.
//
// The blog of an account has one pinned article: pinning one unpins the one
// that was pinned before it. An article that is not published is not pinned,
// because the pin is the first card of the published list of the author.
func (s *Service) Pin(ctx context.Context, userID, postID string, pinned bool) (*Post, error) {
	var out *Post

	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		post, err := q.BlogPostShowByID(ctx, postID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSuchPost
		}
		if err != nil {
			return fmt.Errorf("blog: read the article to pin it: %w", err)
		}
		if post.UserID != userID {
			return ErrNoSuchPost
		}
		if post.State != StatePublished {
			return ErrNotPublished
		}

		if pinned {
			if err := q.BlogPostUnpinOfAuthor(ctx, userID); err != nil {
				return fmt.Errorf("blog: unpin the article of the author: %w", err)
			}
		}

		row, err := q.BlogPostSetPinned(ctx, sqlc.BlogPostSetPinnedParams{
			Pinned: pinned,
			Now:    sqlc.Now(),
			ID:     postID,
			UserID: userID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotPublished
		}
		if err != nil {
			return fmt.Errorf("blog: set the pin of the article: %w", err)
		}
		out = postOf(row)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListPublished answers a page of the public feed.
func (s *Service) ListPublished(ctx context.Context, opts ListOptions) ([]Post, error) {
	page, err := cleanPage(opts)
	if err != nil {
		return nil, err
	}
	rows, err := s.queries.BlogPostListPublished(ctx, sqlc.BlogPostListPublishedParams{
		AuthorID: nullableString(opts.AuthorID),
		Tag:      nullableString(page.tag),
		Query:    nullableString(page.query),
		Offset:   boundedInt32(page.offset),
		Limit:    boundedInt32(page.limit),
	})
	if err != nil {
		return nil, fmt.Errorf("blog: list the public articles: %w", err)
	}
	out := make([]Post, 0, len(rows))
	for _, row := range rows {
		out = append(out, postOfList(row))
	}
	return out, nil
}

// ListFollowing answers a page of the feed of the accounts the caller follows.
func (s *Service) ListFollowing(ctx context.Context, meID string, opts ListOptions) ([]Post, error) {
	page, err := cleanPage(opts)
	if err != nil {
		return nil, err
	}
	rows, err := s.queries.BlogPostListFollowing(ctx, sqlc.BlogPostListFollowingParams{
		MeID:   meID,
		Tag:    nullableString(page.tag),
		Query:  nullableString(page.query),
		Offset: boundedInt32(page.offset),
		Limit:  boundedInt32(page.limit),
	})
	if err != nil {
		return nil, fmt.Errorf("blog: list the articles of the followed accounts: %w", err)
	}
	out := make([]Post, 0, len(rows))
	for _, row := range rows {
		out = append(out, postOfFollowing(row))
	}
	return out, nil
}

// ListMine answers a page of the articles of the caller, drafts included.
func (s *Service) ListMine(ctx context.Context, userID, state, query string, limit, offset int) ([]Post, error) {
	if state != "" && !IsState(state) {
		return nil, invalidInput("the state of the list is not a state of a post")
	}
	limit, offset = clampPage(limit, offset)
	query = cleanQuery(query)

	rows, err := s.queries.BlogPostListMine(ctx, sqlc.BlogPostListMineParams{
		UserID: userID,
		State:  nullableString(state),
		Query:  nullableString(query),
		Offset: boundedInt32(offset),
		Limit:  boundedInt32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("blog: list the articles of the author: %w", err)
	}
	out := make([]Post, 0, len(rows))
	for _, row := range rows {
		out = append(out, postOfMine(row))
	}
	return out, nil
}

// PinnedOfAuthor answers the pinned article of the author, or nil.
func (s *Service) PinnedOfAuthor(ctx context.Context, userID string) (*Post, error) {
	row, err := s.queries.BlogPostPinnedOfAuthor(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("blog: read the pinned article: %w", err)
	}
	post := postOf(row)
	return post, nil
}

// CountOfAuthor answers the number of the published listed articles of the
// author.
func (s *Service) CountOfAuthor(ctx context.Context, userID string) (int, error) {
	count, err := s.queries.BlogPostCountOfAuthor(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("blog: count the articles of the author: %w", err)
	}
	return int(count), nil
}

// AuthorOfID answers the blog space of the account of the identifier.
func (s *Service) AuthorOfID(ctx context.Context, userID string) (*Author, error) {
	row, err := s.queries.BlogAuthorByID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSuchAuthor
	}
	if err != nil {
		return nil, fmt.Errorf("blog: read the author: %w", err)
	}
	return authorOfIDRow(row), nil
}

// AuthorOfUsername answers the blog space of a local account of the name.
func (s *Service) AuthorOfUsername(ctx context.Context, username string) (*Author, error) {
	lowered := strings.ToLower(strings.TrimSpace(username))
	if lowered == "" {
		return nil, ErrNoSuchAuthor
	}
	row, err := s.queries.BlogAuthorByUsername(ctx, lowered)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSuchAuthor
	}
	if err != nil {
		return nil, fmt.Errorf("blog: read the author by the name: %w", err)
	}
	return authorOfUsernameRow(row), nil
}

// TagsPublic answers the tags of the public blog of the instance.
func (s *Service) TagsPublic(ctx context.Context, limit int) ([]Tag, error) {
	limit = clampLimit(limit)
	rows, err := s.queries.BlogPostTagsPublic(ctx, int32(limit))
	if err != nil {
		return nil, fmt.Errorf("blog: list the tags of the blog: %w", err)
	}
	out := make([]Tag, 0, len(rows))
	for _, row := range rows {
		out = append(out, Tag{Tag: row.Tag, Count: int(row.Count)})
	}
	return out, nil
}

// TagsOfAuthor answers the tags of the public articles of the author.
func (s *Service) TagsOfAuthor(ctx context.Context, userID string, limit int) ([]Tag, error) {
	limit = clampLimit(limit)
	rows, err := s.queries.BlogPostTagsOfAuthor(ctx, sqlc.BlogPostTagsOfAuthorParams{
		UserID: userID,
		Limit:  int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("blog: list the tags of the author: %w", err)
	}
	out := make([]Tag, 0, len(rows))
	for _, row := range rows {
		out = append(out, Tag{Tag: row.Tag, Count: int(row.Count)})
	}
	return out, nil
}

// The rules of the fields of a write.

func cleanTitle(input string) (string, error) {
	text := cleanText(input)
	if utf8.RuneCountInString(text) > maxTitle {
		return "", invalidInput("the title is longer than %d characters", maxTitle)
	}
	return text, nil
}

func cleanSummary(input string) (string, error) {
	text := cleanText(input)
	if utf8.RuneCountInString(text) > maxSummary {
		return "", invalidInput("the summary is longer than %d characters", maxSummary)
	}
	return text, nil
}

func cleanContent(input string) (string, error) {
	if len(input) > maxContent {
		return "", invalidInput("the body is longer than %d bytes", maxContent)
	}
	return sanitizeHTML(input), nil
}

func cleanVisibility(input string) (string, error) {
	visibility := strings.TrimSpace(input)
	if visibility == "" {
		return VisibilityPublic, nil
	}
	if !IsVisibility(visibility) {
		return "", invalidInput("the visibility is neither public nor unlisted")
	}
	return visibility, nil
}

func cleanCoverURL(input string) (*string, error) {
	cover := strings.TrimSpace(input)
	if cover == "" {
		return nil, nil
	}
	if len(cover) > maxCoverURL || !allowedBlogAddress(cover, false) {
		return nil, invalidInput("the address of the cover is not an address an image comes from")
	}
	return &cover, nil
}

func cleanTags(input []string) ([]string, error) {
	out := make([]string, 0, len(input))
	seen := make(map[string]bool, len(input))

	for _, raw := range input {
		tag := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "#"))
		tag = cleanText(tag)
		if tag == "" || seen[tag] {
			continue
		}
		if utf8.RuneCountInString(tag) > maxTagLength {
			return nil, invalidInput("a tag is longer than %d characters", maxTagLength)
		}
		seen[tag] = true
		out = append(out, tag)
		if len(out) > maxTags {
			return nil, invalidInput("an article holds more than %d tags", maxTags)
		}
	}
	return out, nil
}

// cleanText drops the control characters of a text and trims its ends.
func cleanText(input string) string {
	var out strings.Builder
	for _, r := range input {
		if r < 0x20 || r == 0x7f {
			if r == '\n' || r == '\t' {
				out.WriteByte(' ')
			}
			continue
		}
		out.WriteRune(r)
	}
	return strings.TrimSpace(out.String())
}

func cleanQuery(input string) string {
	query := cleanText(input)
	if utf8.RuneCountInString(query) > maxQuery {
		return string([]rune(query)[:maxQuery])
	}
	return query
}

// cleanPage reads the page of a public feed.
type page struct {
	tag    string
	query  string
	limit  int
	offset int
}

func cleanPage(opts ListOptions) (page, error) {
	limit, offset := clampPage(opts.Limit, opts.Offset)
	return page{
		tag:    strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(opts.Tag), "#")),
		query:  cleanQuery(opts.Query),
		limit:  limit,
		offset: offset,
	}, nil
}

// boundedInt32 keeps a page value inside the range of the type the query
// takes.
func boundedInt32(value int) int32 {
	if value > math.MaxInt32 {
		return math.MaxInt32
	}
	if value < math.MinInt32 {
		return math.MinInt32
	}
	return int32(value)
}

func clampPage(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = 20
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func clampLimit(limit int) int {
	if limit <= 0 {
		return maxPageSize
	}
	if limit > maxPageSize {
		return maxPageSize
	}
	return limit
}

// slugOf answers the address of an article.
//
// The readable part comes from the title when the title holds letters of the
// Latin scripts. The suffix comes from the identifier of the article, so two
// articles of one title still have two addresses and an address never
// changes when the title does.
func slugOf(title, id string) string {
	var out strings.Builder
	lastHyphen := false
	for _, r := range strings.ToLower(title) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			out.WriteRune(r)
			lastHyphen = false
		case unicode.IsSpace(r) || r == '-' || r == '_':
			if !lastHyphen && out.Len() > 0 {
				out.WriteByte('-')
				lastHyphen = true
			}
		}
		if out.Len() >= 48 {
			break
		}
	}
	base := strings.Trim(out.String(), "-")
	if base == "" {
		base = "post"
	}

	suffix := id
	if len(suffix) > slugSuffixLen {
		suffix = suffix[len(suffix)-slugSuffixLen:]
	}
	return base + "-" + suffix
}

func nullableString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func invalidInput(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, fmt.Sprintf(format, args...))
}

// The converters of the rows of the queries.

func postOf(row sqlc.BlogPost) *Post {
	return &Post{
		ID:             row.ID,
		UserID:         row.UserID,
		Slug:           row.Slug,
		Title:          row.Title,
		Summary:        row.Summary,
		Content:        row.Content,
		CoverURL:       row.CoverURL,
		Visibility:     row.Visibility,
		State:          row.State,
		Tags:           row.Tags,
		Pinned:         row.Pinned,
		ReadingMinutes: int(row.ReadingMinutes),
		ContentVersion: int(row.ContentVersion),
		PublishedAt:    timeOf(row.PublishedAt),
		CreatedAt:      row.CreatedAt.Time,
		UpdatedAt:      row.UpdatedAt.Time,
		RemoteURL:      row.RemoteURL,
		OutboxID:       row.OutboxID,
		timelineNoteID: row.TimelineNoteID,
	}
}

func postOfList(row sqlc.BlogPostListPublishedRow) Post {
	return Post{
		ID:             row.ID,
		UserID:         row.UserID,
		Slug:           row.Slug,
		Title:          row.Title,
		Summary:        row.Summary,
		CoverURL:       row.CoverURL,
		Visibility:     row.Visibility,
		State:          row.State,
		Tags:           row.Tags,
		Pinned:         row.Pinned,
		ReadingMinutes: int(row.ReadingMinutes),
		ContentVersion: int(row.ContentVersion),
		PublishedAt:    timeOf(row.PublishedAt),
		CreatedAt:      row.CreatedAt.Time,
		UpdatedAt:      row.UpdatedAt.Time,
		RemoteURL:      row.RemoteURL,
	}
}

func postOfFollowing(row sqlc.BlogPostListFollowingRow) Post {
	return Post{
		ID:             row.ID,
		UserID:         row.UserID,
		Slug:           row.Slug,
		Title:          row.Title,
		Summary:        row.Summary,
		CoverURL:       row.CoverURL,
		Visibility:     row.Visibility,
		State:          row.State,
		Tags:           row.Tags,
		Pinned:         row.Pinned,
		ReadingMinutes: int(row.ReadingMinutes),
		ContentVersion: int(row.ContentVersion),
		PublishedAt:    timeOf(row.PublishedAt),
		CreatedAt:      row.CreatedAt.Time,
		UpdatedAt:      row.UpdatedAt.Time,
		RemoteURL:      row.RemoteURL,
	}
}

func postOfMine(row sqlc.BlogPostListMineRow) Post {
	return Post{
		ID:             row.ID,
		UserID:         row.UserID,
		Slug:           row.Slug,
		Title:          row.Title,
		Summary:        row.Summary,
		CoverURL:       row.CoverURL,
		Visibility:     row.Visibility,
		State:          row.State,
		Tags:           row.Tags,
		Pinned:         row.Pinned,
		ReadingMinutes: int(row.ReadingMinutes),
		ContentVersion: int(row.ContentVersion),
		PublishedAt:    timeOf(row.PublishedAt),
		CreatedAt:      row.CreatedAt.Time,
		UpdatedAt:      row.UpdatedAt.Time,
		RemoteURL:      row.RemoteURL,
	}
}

func authorOfIDRow(row sqlc.BlogAuthorByIDRow) *Author {
	return &Author{
		ID:          row.ID,
		Username:    row.Username,
		Name:        row.Name,
		Host:        row.Host,
		AvatarURL:   row.AvatarURL,
		Description: row.Description,
	}
}

func authorOfUsernameRow(row sqlc.BlogAuthorByUsernameRow) *Author {
	return &Author{
		ID:          row.ID,
		Username:    row.Username,
		Name:        row.Name,
		Host:        row.Host,
		AvatarURL:   row.AvatarURL,
		Description: row.Description,
	}
}

func timeOf(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	moment := value.Time
	return &moment
}
