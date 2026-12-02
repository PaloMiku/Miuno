//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package gallery_test

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/featured"
	"github.com/PaloMiku/miuno/internal/core/gallery"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/dbtest_test/anAccount-01.sql
var sqlFixturedbtesttestanAccount01 string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// aService returns the service of the gallery of the instance.
func aService(pool *db.Pool) *gallery.Service {
	featuredService := featured.NewService(pool, sqlc.New(pool), &config.Config{})
	return gallery.NewService(pool, sqlc.New(pool), featuredService)
}

// anAccount writes an account down and answers with it.
func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, name string) *sqlc.User {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestanAccount01, id, name); err != nil {
		t.Fatalf("write the account %s: %v", name, err)
	}

	account, err := user.NewService(pool, sqlc.New(pool), &config.Config{}).FindByID(ctx, id)
	if err != nil {
		t.Fatalf("read the account %s: %v", name, err)
	}
	return account
}

// text answers with a pointer to the text.
func text(value string) *string {
	return &value
}

// aPost writes a post down and answers with it.
func aPost(t *testing.T, ctx context.Context, service *gallery.Service, owner *sqlc.User, post gallery.Post) *sqlc.GalleryPost {
	t.Helper()

	if post.FileIDs == nil {
		post.FileIDs = []string{}
	}

	created, err := service.Create(ctx, owner.ID, post)
	if err != nil {
		t.Fatalf("write the post %q: %v", post.Title, err)
	}
	return created
}

// thePost reads a post back and answers with it.
func thePost(t *testing.T, ctx context.Context, service *gallery.Service, postID string) *sqlc.GalleryPost {
	t.Helper()

	found, err := service.Find(ctx, postID)
	if err != nil {
		t.Fatalf("read the post: %v", err)
	}
	if found == nil {
		t.Fatalf("the post %s is not there", postID)
	}
	return found
}

// titles answers the titles of a page, in the order of the page.
func titles(posts []*sqlc.GalleryPost) []string {
	out := make([]string, 0, len(posts))
	for _, post := range posts {
		out = append(out, post.Title)
	}
	return out
}

// TestAPostIsWrittenAndReadByItsIdentifier checks what a gallery post keeps.
func TestAPostIsWrittenAndReadByItsIdentifier(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	post := aPost(t, ctx, service, alice, gallery.Post{
		Title:       "the title",
		Description: text("the description"),
		FileIDs:     []string{"file-a", "file-b"},
		IsSensitive: true,
	})

	found := thePost(t, ctx, service, post.ID)
	if found.Title != "the title" || found.Description == nil || *found.Description != "the description" {
		t.Fatalf("the post answered %q and %v", found.Title, found.Description)
	}
	if found.UserID != alice.ID {
		t.Fatalf("the post belongs to %s, the row names %s", alice.ID, found.UserID)
	}
	if len(found.FileIDs) != 2 || found.FileIDs[0] != "file-a" || found.FileIDs[1] != "file-b" {
		t.Fatalf("the files of the post were changed: %v", found.FileIDs)
	}
	if !found.IsSensitive || found.LikedCount != 0 {
		t.Fatalf("the post answered sensitive %v and %d likes", found.IsSensitive, found.LikedCount)
	}
	if !sqlc.HasMoment(found.UpdatedAt) {
		t.Fatal("the post names no moment it was written at")
	}
	if len(found.Tags) != 0 {
		t.Fatalf("a new post carries tags: %v", found.Tags)
	}
}

// TestThePageOfThePostsOfAnAccountWalksThemDown checks pagination.
func TestThePageOfThePostsOfAnAccountWalksThemDown(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	first := aPost(t, ctx, service, alice, gallery.Post{Title: "first"})
	second := aPost(t, ctx, service, alice, gallery.Post{Title: "second"})
	third := aPost(t, ctx, service, alice, gallery.Post{Title: "third"})
	aPost(t, ctx, service, bob, gallery.Post{Title: "bob's post"})

	page, err := service.OfOwner(ctx, alice.ID, gallery.ListOptions{Limit: 2})
	if err != nil {
		t.Fatalf("read the first page: %v", err)
	}
	if got := titles(page); len(got) != 2 || got[0] != "third" || got[1] != "second" {
		t.Fatalf("the first page holds the two newest posts, the page answered %v", got)
	}

	next, err := service.OfOwner(ctx, alice.ID, gallery.ListOptions{Limit: 2, UntilID: &page[1].ID})
	if err != nil {
		t.Fatalf("read the next page: %v", err)
	}
	if got := titles(next); len(got) != 1 || got[0] != "first" {
		t.Fatalf("the next page holds the oldest post, the page answered %v", got)
	}

	up, err := service.OfOwner(ctx, alice.ID, gallery.ListOptions{Limit: 2, SinceID: &first.ID})
	if err != nil {
		t.Fatalf("read the page that walks up: %v", err)
	}
	if got := titles(up); len(got) != 2 || got[0] != "second" || got[1] != "third" {
		t.Fatalf("the page that walks up holds the two posts above the first, the page answered %v", got)
	}

	all, err := service.All(ctx, gallery.ListOptions{Limit: 10})
	if err != nil {
		t.Fatalf("read every post: %v", err)
	}
	if len(all) != 4 {
		t.Fatalf("the instance holds four posts, the list answered %d", len(all))
	}

	if second.ID >= third.ID {
		t.Fatalf("the posts are ordered by their identifiers, %s came after %s", second.ID, third.ID)
	}
}

// TestThePropertiesOfAPostAreChanged checks which changes the update keeps.
func TestThePropertiesOfAPostAreChanged(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	post := aPost(t, ctx, service, alice, gallery.Post{
		Title:       "the title",
		Description: text("the description"),
		FileIDs:     []string{"file-a"},
	})
	written := thePost(t, ctx, service, post.ID)

	time.Sleep(2 * time.Millisecond)

	title := "the new title"
	updated, err := service.Update(ctx, alice.ID, post.ID, gallery.Patch{Title: &title})
	if err != nil {
		t.Fatalf("update the post: %v", err)
	}
	if updated.Title != title {
		t.Fatalf("the title was changed, the post answered %q", updated.Title)
	}
	if updated.Description == nil || *updated.Description != "the description" {
		t.Fatalf("the description the update left out was changed: %v", updated.Description)
	}
	if len(updated.FileIDs) != 1 || updated.FileIDs[0] != "file-a" {
		t.Fatalf("the files the update left out were changed: %v", updated.FileIDs)
	}
	if !sqlc.HasMoment(updated.UpdatedAt) || !updated.UpdatedAt.Time.After(written.UpdatedAt.Time) {
		t.Fatalf("the moment the post was written to did not move: %v", updated.UpdatedAt)
	}

	updated, err = service.Update(ctx, alice.ID, post.ID, gallery.Patch{
		DescriptionSet: true,
		FileIDs:        []string{"file-b", "file-c"},
	})
	if err != nil {
		t.Fatalf("clear the description and replace the files: %v", err)
	}
	if updated.Description != nil {
		t.Fatalf("the description was cleared, the post answered %q", *updated.Description)
	}
	if len(updated.FileIDs) != 2 || updated.FileIDs[0] != "file-b" || updated.FileIDs[1] != "file-c" {
		t.Fatalf("the files were replaced, the post answered %v", updated.FileIDs)
	}

	unchanged, err := service.Update(ctx, bob.ID, post.ID, gallery.Patch{Title: text("bob's title")})
	if err != nil {
		t.Fatalf("the update of another account answered with an error: %v", err)
	}
	if unchanged.Title != title {
		t.Fatalf("another account changed the post to %q", unchanged.Title)
	}

	if _, err := service.Update(ctx, alice.ID, "no-such-post", gallery.Patch{}); !errors.Is(err, gallery.ErrNoSuchPost) {
		t.Fatalf("the update of a post that is not there answered %v", err)
	}
}

// TestAPostIsLikedOnce checks the marks and the count of the likes.
func TestAPostIsLikedOnce(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)
	featured.SetDefaultStore(featured.NewStore())
	t.Cleanup(func() { featured.SetDefaultStore(featured.NewStore()) })

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	carol := anAccount(t, ctx, pool, "carol")

	post := aPost(t, ctx, service, alice, gallery.Post{Title: "a post"})

	if err := service.Like(ctx, alice.ID, post.ID); !errors.Is(err, gallery.ErrYourPost) {
		t.Fatalf("the author liked the post, the answer was %v", err)
	}
	if err := service.Like(ctx, bob.ID, post.ID); err != nil {
		t.Fatalf("like the post: %v", err)
	}
	if err := service.Like(ctx, bob.ID, post.ID); !errors.Is(err, gallery.ErrAlreadyLiked) {
		t.Fatalf("the account liked the post twice, the answer was %v", err)
	}

	if found := thePost(t, ctx, service, post.ID); found.LikedCount != 1 {
		t.Fatalf("one account liked the post, the count answered %d", found.LikedCount)
	}

	liked, err := service.LikedAmong(ctx, bob.ID, []string{post.ID, "no-such-post"})
	if err != nil {
		t.Fatalf("read the marks of the account: %v", err)
	}
	if !liked[post.ID] {
		t.Fatal("the mark of the account is not read")
	}

	ranking := featured.NewService(pool, sqlc.New(pool), &config.Config{}).GalleryPosts(100)
	if len(ranking) != 1 || ranking[0] != post.ID {
		t.Fatalf("the liked post did not join the gallery ranking: %v", ranking)
	}

	if err := service.Like(ctx, carol.ID, post.ID); err != nil {
		t.Fatalf("like the post from another account: %v", err)
	}
	if found := thePost(t, ctx, service, post.ID); found.LikedCount != 2 {
		t.Fatalf("two accounts liked the post, the count answered %d", found.LikedCount)
	}

	likes, err := service.LikesOfUser(ctx, carol.ID, gallery.ListOptions{Limit: 10})
	if err != nil {
		t.Fatalf("read the marks of the account: %v", err)
	}
	if len(likes) != 1 || likes[0].GalleryPost.ID != post.ID {
		t.Fatalf("the account has one mark, the list answered %v", likes)
	}

	if err := service.Unlike(ctx, bob.ID, post.ID); err != nil {
		t.Fatalf("unlike the post: %v", err)
	}
	if err := service.Unlike(ctx, bob.ID, post.ID); !errors.Is(err, gallery.ErrNotLiked) {
		t.Fatalf("the account unliked the post twice, the answer was %v", err)
	}
	if found := thePost(t, ctx, service, post.ID); found.LikedCount != 1 {
		t.Fatalf("one account still likes the post, the count answered %d", found.LikedCount)
	}
}

// TestThePopularPostsAreTheLikedOnes checks the order of the popular list.
func TestThePopularPostsAreTheLikedOnes(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)
	featured.SetDefaultStore(featured.NewStore())
	t.Cleanup(func() { featured.SetDefaultStore(featured.NewStore()) })

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	carol := anAccount(t, ctx, pool, "carol")

	first := aPost(t, ctx, service, alice, gallery.Post{Title: "first"})
	second := aPost(t, ctx, service, alice, gallery.Post{Title: "second"})
	third := aPost(t, ctx, service, alice, gallery.Post{Title: "third"})

	if err := service.Like(ctx, bob.ID, first.ID); err != nil {
		t.Fatalf("like the first post: %v", err)
	}
	if err := service.Like(ctx, bob.ID, second.ID); err != nil {
		t.Fatalf("like the second post: %v", err)
	}
	if err := service.Like(ctx, carol.ID, second.ID); err != nil {
		t.Fatalf("like the second post from another account: %v", err)
	}

	popular, err := service.Popular(ctx)
	if err != nil {
		t.Fatalf("read the popular posts: %v", err)
	}
	if got := titles(popular); len(got) != 2 || got[0] != "second" || got[1] != "first" {
		t.Fatalf("the popular list holds the liked posts, the list answered %v", got)
	}
	for _, post := range popular {
		if post.ID == third.ID {
			t.Fatal("the post nobody liked is in the popular list")
		}
	}
}

// TestAPostIsDeletedWithTheMarks checks the cascade of a post.
func TestAPostIsDeletedWithTheMarks(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)
	featured.SetDefaultStore(featured.NewStore())
	t.Cleanup(func() { featured.SetDefaultStore(featured.NewStore()) })

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	post := aPost(t, ctx, service, alice, gallery.Post{Title: "a post"})
	if err := service.Like(ctx, bob.ID, post.ID); err != nil {
		t.Fatalf("like the post: %v", err)
	}

	if err := service.Delete(ctx, post.ID); err != nil {
		t.Fatalf("delete the post: %v", err)
	}
	if found, err := service.Find(ctx, post.ID); err != nil {
		t.Fatalf("read the deleted post: %v", err)
	} else if found != nil {
		t.Fatalf("the deleted post is still there: %v", found)
	}

	likes, err := service.LikesOfUser(ctx, bob.ID, gallery.ListOptions{Limit: 10})
	if err != nil {
		t.Fatalf("read the marks after the deletion: %v", err)
	}
	if len(likes) != 0 {
		t.Fatalf("the marks of the deleted post stayed: %v", likes)
	}
}
