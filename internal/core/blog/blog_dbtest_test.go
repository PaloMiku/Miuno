//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package blog_test

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/core/blog"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/blog_dbtest_test/anAccount-01.sql
var sqlFixtureBlogAnAccount string

//go:embed testdata/sql/blog_dbtest_test/aFollowing-01.sql
var sqlFixtureBlogFollowing string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// anAccount writes an account down and answers with its identifier.
func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, username string) string {
	t.Helper()
	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixtureBlogAnAccount, id, username); err != nil {
		t.Fatalf("write the account %s: %v", username, err)
	}
	return id
}

// aDraft writes a draft of the author down.
func aDraft(t *testing.T, ctx context.Context, service *blog.Service, userID, title string) *blog.Post {
	t.Helper()
	post, err := service.Create(ctx, userID, blog.CreateOptions{
		Title:      title,
		Summary:    "a summary",
		Content:    "<p>a body</p>",
		Visibility: blog.VisibilityPublic,
		Tags:       []string{"go", "blog"},
	})
	if err != nil {
		t.Fatalf("write the draft %q: %v", title, err)
	}
	return post
}

// TestADraftIsReadByItsAuthorAlone holds the rule of the states of a post.
func TestADraftIsReadByItsAuthorAlone(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := blog.NewService(pool, sqlcQueries(pool))

	me := anAccount(t, ctx, pool, "writer")
	other := anAccount(t, ctx, pool, "reader")

	post := aDraft(t, ctx, service, me, "Not published")

	if _, err := service.FindVisibleByID(ctx, post.ID, me); err != nil {
		t.Fatalf("the author reads the draft: %v", err)
	}
	if _, err := service.FindVisibleByID(ctx, post.ID, other); !errors.Is(err, blog.ErrNoSuchPost) {
		t.Fatalf("the stranger reads the draft: %v", err)
	}
	if _, err := service.FindVisibleBySlug(ctx, post.Slug, ""); !errors.Is(err, blog.ErrNoSuchPost) {
		t.Fatalf("an anonymous reader reads the draft: %v", err)
	}

	if _, err := service.Update(ctx, other, post.ID, blog.UpdateOptions{Title: "stolen"}); !errors.Is(err, blog.ErrNoSuchPost) {
		t.Fatalf("a stranger writes the draft: %v", err)
	}
	if err := service.Delete(ctx, other, post.ID); !errors.Is(err, blog.ErrNoSuchPost) {
		t.Fatalf("a stranger takes the draft away: %v", err)
	}
}

// TestTheVersionOfAnAutosaveIsTheFence holds that a slow save cannot put an
// old body on top of a newer one.
func TestTheVersionOfAnAutosaveIsTheFence(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := blog.NewService(pool, sqlcQueries(pool))

	me := anAccount(t, ctx, pool, "writer")
	post := aDraft(t, ctx, service, me, "Versioned")

	first, err := service.Update(ctx, me, post.ID, blog.UpdateOptions{
		Title:      "Versioned",
		Content:    "<p>newer body</p>",
		Visibility: blog.VisibilityPublic,
		Version:    post.ContentVersion,
	})
	if err != nil {
		t.Fatalf("write the newer body: %v", err)
	}
	if first.ContentVersion != post.ContentVersion+1 {
		t.Fatalf("the version is %d, expected %d", first.ContentVersion, post.ContentVersion+1)
	}

	// The slow save read the version before the newer body, so it is refused
	// and the newer body stays.
	if _, err := service.Update(ctx, me, post.ID, blog.UpdateOptions{
		Title:      "Versioned",
		Content:    "<p>older body</p>",
		Visibility: blog.VisibilityPublic,
		Version:    post.ContentVersion,
	}); !errors.Is(err, blog.ErrVersionConflict) {
		t.Fatalf("the slow save was applied: %v", err)
	}

	current, err := service.FindByID(ctx, post.ID)
	if err != nil {
		t.Fatalf("read the article: %v", err)
	}
	if current.Content != "<p>newer body</p>" {
		t.Fatalf("the body is %q", current.Content)
	}
}

// TestUnlistedIsOutOfTheFeedButReadable holds the meaning of the unlisted
// visibility.
func TestUnlistedIsOutOfTheFeedButReadable(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := blog.NewService(pool, sqlcQueries(pool))

	me := anAccount(t, ctx, pool, "writer")

	listed := aDraft(t, ctx, service, me, "Listed")
	unlisted := aDraft(t, ctx, service, me, "Unlisted")
	unlisted, err := service.Update(ctx, me, unlisted.ID, blog.UpdateOptions{
		Title:      unlisted.Title,
		Content:    unlisted.Content,
		Visibility: blog.VisibilityUnlisted,
		Version:    unlisted.ContentVersion,
	})
	if err != nil {
		t.Fatalf("make the article unlisted: %v", err)
	}
	for _, post := range []*blog.Post{listed, unlisted} {
		if _, err := service.Publish(ctx, me, post.ID); err != nil {
			t.Fatalf("publish %q: %v", post.Title, err)
		}
	}

	page, err := service.ListPublished(ctx, blog.ListOptions{Limit: 20})
	if err != nil {
		t.Fatalf("read the feed: %v", err)
	}
	if len(page) != 1 || page[0].ID != listed.ID {
		t.Fatalf("the feed holds %d articles, and it holds the listed one alone", len(page))
	}

	if _, err := service.FindVisibleBySlug(ctx, unlisted.Slug, ""); err != nil {
		t.Fatalf("the unlisted article is read by its address: %v", err)
	}

	// A draft never reaches the feed either.
	draft := aDraft(t, ctx, service, me, "Draft")
	page, err = service.ListPublished(ctx, blog.ListOptions{Limit: 20})
	if err != nil {
		t.Fatalf("read the feed again: %v", err)
	}
	for _, post := range page {
		if post.ID == draft.ID {
			t.Fatal("the feed holds the draft")
		}
	}
}

// TestTheUnpublishingTakesTheAddressAway holds that the address of an article
// stops answering after the article returns to the drafts.
func TestTheUnpublishingTakesTheAddressAway(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := blog.NewService(pool, sqlcQueries(pool))

	me := anAccount(t, ctx, pool, "writer")
	post := aDraft(t, ctx, service, me, "Withdrawn")
	if _, err := service.Publish(ctx, me, post.ID); err != nil {
		t.Fatalf("publish the article: %v", err)
	}
	if _, err := service.FindVisibleBySlug(ctx, post.Slug, "stranger"); err != nil {
		t.Fatalf("the published article is read: %v", err)
	}

	if _, err := service.Unpublish(ctx, me, post.ID); err != nil {
		t.Fatalf("unpublish the article: %v", err)
	}
	if _, err := service.FindVisibleBySlug(ctx, post.Slug, "stranger"); !errors.Is(err, blog.ErrNoSuchPost) {
		t.Fatalf("the withdrawn address still answers: %v", err)
	}
	if _, err := service.FindVisibleByID(ctx, post.ID, me); err != nil {
		t.Fatalf("the author still reads the draft: %v", err)
	}
}

// TestTheFeedsFollowTheFollows holds that the feed of the followed accounts
// holds their published articles and no others.
func TestTheFeedsFollowTheFollows(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := blog.NewService(pool, sqlcQueries(pool))

	me := anAccount(t, ctx, pool, "reader")
	followed := anAccount(t, ctx, pool, "followed")
	stranger := anAccount(t, ctx, pool, "stranger")

	if _, err := pool.Exec(ctx, sqlFixtureBlogFollowing, mid.AID(time.Now()), me, followed); err != nil {
		t.Fatalf("follow the account: %v", err)
	}

	ofFollowed := aDraft(t, ctx, service, followed, "Of the followed")
	ofStranger := aDraft(t, ctx, service, stranger, "Of a stranger")
	if _, err := service.Publish(ctx, followed, ofFollowed.ID); err != nil {
		t.Fatalf("publish the article of the followed account: %v", err)
	}
	if _, err := service.Publish(ctx, stranger, ofStranger.ID); err != nil {
		t.Fatalf("publish the article of the stranger: %v", err)
	}

	feed, err := service.ListFollowing(ctx, me, blog.ListOptions{Limit: 20})
	if err != nil {
		t.Fatalf("read the feed of the followed accounts: %v", err)
	}
	if len(feed) != 1 || feed[0].ID != ofFollowed.ID {
		t.Fatalf("the feed holds %d articles, and it holds the article of the followed account alone", len(feed))
	}
}

// TestThePinnedArticleIsOne holds the pin of the blog of an author.
func TestThePinnedArticleIsOne(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := blog.NewService(pool, sqlcQueries(pool))

	me := anAccount(t, ctx, pool, "writer")
	first := aDraft(t, ctx, service, me, "First")
	second := aDraft(t, ctx, service, me, "Second")
	for _, post := range []*blog.Post{first, second} {
		if _, err := service.Publish(ctx, me, post.ID); err != nil {
			t.Fatalf("publish %q: %v", post.Title, err)
		}
	}

	if _, err := service.Pin(ctx, me, first.ID, true); err != nil {
		t.Fatalf("pin the first article: %v", err)
	}
	if _, err := service.Pin(ctx, me, second.ID, true); err != nil {
		t.Fatalf("pin the second article: %v", err)
	}

	pinned, err := service.PinnedOfAuthor(ctx, me)
	if err != nil {
		t.Fatalf("read the pinned article: %v", err)
	}
	if pinned == nil || pinned.ID != second.ID {
		t.Fatalf("the pinned article is %v, expected the second one", pinned)
	}

	feed, err := service.ListPublished(ctx, blog.ListOptions{AuthorID: me, Limit: 20})
	if err != nil {
		t.Fatalf("read the articles of the author: %v", err)
	}
	if len(feed) != 2 || feed[0].ID != second.ID {
		t.Fatalf("the feed of the author does not open with the pinned article")
	}
}

// TestTheDraftIsPublishedWithATitleAndABody holds the rule of the publication.
func TestTheDraftIsPublishedWithATitleAndABody(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := blog.NewService(pool, sqlcQueries(pool))

	me := anAccount(t, ctx, pool, "writer")
	post, err := service.Create(ctx, me, blog.CreateOptions{Content: "<p>a body</p>"})
	if err != nil {
		t.Fatalf("write the draft: %v", err)
	}
	if _, err := service.Publish(ctx, me, post.ID); !errors.Is(err, blog.ErrTitleRequired) {
		t.Fatalf("the untitled article was published: %v", err)
	}

	post, err = service.Update(ctx, me, post.ID, blog.UpdateOptions{
		Title:      "Titled",
		Content:    "",
		Visibility: blog.VisibilityPublic,
		Version:    post.ContentVersion,
	})
	if err != nil {
		t.Fatalf("write the title: %v", err)
	}
	if _, err := service.Publish(ctx, me, post.ID); !errors.Is(err, blog.ErrContentRequired) {
		t.Fatalf("the bodiless article was published: %v", err)
	}
}

// TestTheTagsOfTheAuthorAreListed holds the tag side of the blog.
func TestTheTagsOfTheAuthorAreListed(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := blog.NewService(pool, sqlcQueries(pool))

	me := anAccount(t, ctx, pool, "writer")
	post := aDraft(t, ctx, service, me, "Tagged")
	if _, err := service.Publish(ctx, me, post.ID); err != nil {
		t.Fatalf("publish the article: %v", err)
	}

	tags, err := service.TagsOfAuthor(ctx, me, 20)
	if err != nil {
		t.Fatalf("read the tags of the author: %v", err)
	}
	if len(tags) != 2 {
		t.Fatalf("the author holds %d tags, expected two", len(tags))
	}
	tags, err = service.TagsPublic(ctx, 20)
	if err != nil {
		t.Fatalf("read the tags of the blog: %v", err)
	}
	if len(tags) != 2 {
		t.Fatalf("the blog holds %d tags, expected two", len(tags))
	}
}

func TestSuspendedAuthorIsHiddenFromBlogReaders(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	service := blog.NewService(pool, queries)
	author := anAccount(t, ctx, pool, "suspended-writer")
	reader := anAccount(t, ctx, pool, "reader")
	if err := queries.FollowingCreate(ctx, sqlc.FollowingCreateParams{ID: mid.AID(time.Now()), FollowerID: reader, FolloweeID: author}); err != nil {
		t.Fatal(err)
	}
	post := aDraft(t, ctx, service, author, "Moderated")
	if _, err := service.Publish(ctx, author, post.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Pin(ctx, author, post.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := queries.UserSuspend(ctx, author); err != nil {
		t.Fatal(err)
	}
	t.Run("article", func(t *testing.T) {
		if _, err := service.FindVisibleByID(ctx, post.ID, reader); !errors.Is(err, blog.ErrNoSuchPost) {
			t.Errorf("article by ID: %v", err)
		}
		if _, err := service.FindVisibleBySlug(ctx, post.Slug, ""); !errors.Is(err, blog.ErrNoSuchPost) {
			t.Errorf("article by slug: %v", err)
		}
	})
	t.Run("lists", func(t *testing.T) {
		if posts, err := service.ListPublished(ctx, blog.ListOptions{}); err != nil || len(posts) != 0 {
			t.Errorf("public feed: %v, %v", posts, err)
		}
		if posts, err := service.ListFollowing(ctx, reader, blog.ListOptions{}); err != nil || len(posts) != 0 {
			t.Errorf("following feed: %v, %v", posts, err)
		}
		if post, err := service.PinnedOfAuthor(ctx, author); err != nil || post != nil {
			t.Errorf("pinned article: %v, %v", post, err)
		}
		if count, err := service.CountOfAuthor(ctx, author); err != nil || count != 0 {
			t.Errorf("article count: %d, %v", count, err)
		}
	})
	t.Run("author and tags", func(t *testing.T) {
		if _, err := service.AuthorOfUsername(ctx, "suspended-writer"); !errors.Is(err, blog.ErrNoSuchAuthor) {
			t.Errorf("author: %v", err)
		}
		if tags, err := service.TagsPublic(ctx, 20); err != nil || len(tags) != 0 {
			t.Errorf("public tags: %v, %v", tags, err)
		}
		if tags, err := service.TagsOfAuthor(ctx, author, 20); err != nil || len(tags) != 0 {
			t.Errorf("author tags: %v, %v", tags, err)
		}
	})
}

// sqlcQueries imports the queries of the compiler of the queries through the
// service of the blog.
//
// The package of the blog owns the pool and the queries, so a test of the
// domain reads the queries from the package that the compiler wrote rather
// than from a second compiler object.
func sqlcQueries(pool *db.Pool) *sqlc.Queries {
	return sqlc.New(pool)
}
