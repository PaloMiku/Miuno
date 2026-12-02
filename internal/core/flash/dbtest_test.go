//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package flash_test

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/flash"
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

// aService returns the service of the Plays of the instance.
//
// The service reads no policy: a Play is not bounded by a role, only by the
// rate of the endpoints that write one.
func aService(pool *db.Pool) *flash.Service {
	return flash.NewService(sqlc.New(pool))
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

// aPlay writes a Play down and answers with it.
func aPlay(t *testing.T, ctx context.Context, service *flash.Service, owner *sqlc.User, play flash.Play) *sqlc.Flash {
	t.Helper()

	if play.Script == "" {
		play.Script = "({});"
	}
	if play.Visibility == "" {
		play.Visibility = flash.VisibilityPublic
	}
	if play.Permissions == nil {
		play.Permissions = []string{}
	}

	created, err := service.Create(ctx, owner.ID, play)
	if err != nil {
		t.Fatalf("write the play %q: %v", play.Title, err)
	}
	return created
}

// thePlay reads a Play back and answers with it.
func thePlay(t *testing.T, ctx context.Context, service *flash.Service, flashID string) *sqlc.Flash {
	t.Helper()

	found, err := service.Find(ctx, flashID)
	if err != nil {
		t.Fatalf("read the play: %v", err)
	}
	if found == nil {
		t.Fatalf("the play %s is not there", flashID)
	}
	return found
}

// titles answers the titles of the Plays of a page, in the order of the page.
func titles(plays []*sqlc.Flash) []string {
	out := make([]string, 0, len(plays))
	for _, play := range plays {
		out = append(out, play.Title)
	}
	return out
}

// TestAPlayIsReadByItsIdentifierWhateverItsVisibility checks what a private
// Play is and what it is not.
//
// The upstream flash/show endpoint answers a Play by its identifier whatever
// its visibility, so a private Play is a Play the profile and the lists leave
// out rather than one that is hidden from a reader who knows its identifier.
func TestAPlayIsReadByItsIdentifierWhateverItsVisibility(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")

	published := aPlay(t, ctx, service, alice, flash.Play{Title: "published"})
	hidden := aPlay(t, ctx, service, alice, flash.Play{Title: "hidden", Visibility: flash.VisibilityPrivate})

	if found := thePlay(t, ctx, service, hidden.ID); found.Title != "hidden" {
		t.Fatalf("the private play is read by its identifier, the title answered was %q", found.Title)
	}

	own, err := service.OfOwner(ctx, alice.ID, false, flash.ListOptions{Limit: 10})
	if err != nil {
		t.Fatalf("read the plays of the owner: %v", err)
	}
	if len(own) != 2 {
		t.Fatalf("the owner wrote two plays, the list answered with %d", len(own))
	}

	anybody, err := service.OfOwner(ctx, alice.ID, true, flash.ListOptions{Limit: 10})
	if err != nil {
		t.Fatalf("read the public plays of the owner: %v", err)
	}
	if len(anybody) != 1 || anybody[0].ID != published.ID {
		t.Fatalf("the public list of the owner holds the published play alone, the list answered %v", titles(anybody))
	}
}

// TestThePageOfThePlaysOfAnAccountWalksThemDown checks the pagination of a list
// of Plays.
func TestThePageOfThePlaysOfAnAccountWalksThemDown(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")

	first := aPlay(t, ctx, service, alice, flash.Play{Title: "first"})
	second := aPlay(t, ctx, service, alice, flash.Play{Title: "second"})
	third := aPlay(t, ctx, service, alice, flash.Play{Title: "third"})

	page, err := service.OfOwner(ctx, alice.ID, false, flash.ListOptions{Limit: 2})
	if err != nil {
		t.Fatalf("read the first page: %v", err)
	}
	if got := titles(page); len(got) != 2 || got[0] != "third" || got[1] != "second" {
		t.Fatalf("the first page holds the two newest plays, the page answered %v", got)
	}

	next, err := service.OfOwner(ctx, alice.ID, false, flash.ListOptions{Limit: 2, UntilID: &page[1].ID})
	if err != nil {
		t.Fatalf("read the next page: %v", err)
	}
	if got := titles(next); len(got) != 1 || got[0] != "first" {
		t.Fatalf("the next page holds the oldest play, the page answered %v", got)
	}

	// A page that names the play it starts at walks up rather than down, which
	// is the rule of the upstream QueryService.
	up, err := service.OfOwner(ctx, alice.ID, false, flash.ListOptions{Limit: 2, SinceID: &first.ID})
	if err != nil {
		t.Fatalf("read the page that walks up: %v", err)
	}
	if got := titles(up); len(got) != 2 || got[0] != "second" || got[1] != "third" {
		t.Fatalf("the page that walks up holds the two plays above the first, the page answered %v", got)
	}

	if second.ID >= third.ID {
		t.Fatalf("the plays are ordered by their identifiers, %s came after %s", second.ID, third.ID)
	}
}

// TestThePropertiesOfAPlayAreChanged checks what flash/update changes and what
// it keeps.
func TestThePropertiesOfAPlayAreChanged(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	play := aPlay(t, ctx, service, alice, flash.Play{
		Title:       "the title",
		Summary:     "the summary",
		Script:      "({ a: 1 });",
		Permissions: []string{"read:notes"},
	})
	written := thePlay(t, ctx, service, play.ID)

	// The moment of a Play is kept to the microsecond, and the update writes a
	// new one: a pause of a millisecond keeps the two apart whatever the clock
	// of the machine reads.
	time.Sleep(2 * time.Millisecond)

	title := "the new title"
	if err := service.Update(ctx, alice.ID, play.ID, flash.Patch{Title: &title}); err != nil {
		t.Fatalf("update the play: %v", err)
	}

	found := thePlay(t, ctx, service, play.ID)
	if found.Title != title {
		t.Fatalf("the title was changed, the play answered %q", found.Title)
	}
	if found.Summary != "the summary" || found.Script != "({ a: 1 });" {
		t.Fatalf("the properties the update left out were changed: %q, %q", found.Summary, found.Script)
	}
	if len(found.Permissions) != 1 || found.Permissions[0] != "read:notes" {
		t.Fatalf("the permissions the update left out were changed: %v", found.Permissions)
	}
	if !sqlc.HasMoment(found.UpdatedAt) || !found.UpdatedAt.Time.After(written.UpdatedAt.Time) {
		t.Fatalf("the moment the play was written to did not move: %v", found.UpdatedAt)
	}

	// The permissions are the property of the update that a null keeps and an
	// empty list clears.
	if err := service.Update(ctx, alice.ID, play.ID, flash.Patch{Permissions: []string{}}); err != nil {
		t.Fatalf("clear the permissions: %v", err)
	}
	if found := thePlay(t, ctx, service, play.ID); len(found.Permissions) != 0 {
		t.Fatalf("the permissions were cleared, the play answered %v", found.Permissions)
	}

	if err := service.Update(ctx, alice.ID, play.ID, flash.Patch{}); err != nil {
		t.Fatalf("update the play with no change: %v", err)
	}
	if found := thePlay(t, ctx, service, play.ID); found.Title != title {
		t.Fatalf("an update of no property changed the title to %q", found.Title)
	}

	if err := service.Update(ctx, bob.ID, play.ID, flash.Patch{Title: &title}); !errors.Is(err, flash.ErrAccessDenied) {
		t.Fatalf("another account changed the play, the answer was %v", err)
	}
	if err := service.Update(ctx, alice.ID, "no-such-play", flash.Patch{}); !errors.Is(err, flash.ErrNoSuchFlash) {
		t.Fatalf("the update of a play that is not there answered %v", err)
	}
}

// TestAPlayIsLikedOnce checks the marks of the Plays.
func TestAPlayIsLikedOnce(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	play := aPlay(t, ctx, service, alice, flash.Play{Title: "a play"})

	if err := service.Like(ctx, alice.ID, play.ID); !errors.Is(err, flash.ErrYourFlash) {
		t.Fatalf("the author liked its own play, the answer was %v", err)
	}
	if err := service.Like(ctx, bob.ID, "no-such-play"); !errors.Is(err, flash.ErrNoSuchFlash) {
		t.Fatalf("the like of a play that is not there answered %v", err)
	}

	if err := service.Like(ctx, bob.ID, play.ID); err != nil {
		t.Fatalf("like the play: %v", err)
	}
	if got := thePlay(t, ctx, service, play.ID).LikedCount; got != 1 {
		t.Fatalf("the play is liked once, the count answered %d", got)
	}
	if err := service.Like(ctx, bob.ID, play.ID); !errors.Is(err, flash.ErrAlreadyLiked) {
		t.Fatalf("the play was liked twice, the answer was %v", err)
	}
	if got := thePlay(t, ctx, service, play.ID).LikedCount; got != 1 {
		t.Fatalf("the second like counted, the count answered %d", got)
	}

	if err := service.Unlike(ctx, bob.ID, play.ID); err != nil {
		t.Fatalf("take the like away: %v", err)
	}
	if got := thePlay(t, ctx, service, play.ID).LikedCount; got != 0 {
		t.Fatalf("the only like was taken away, the count answered %d", got)
	}
	if err := service.Unlike(ctx, bob.ID, play.ID); !errors.Is(err, flash.ErrNotLiked) {
		t.Fatalf("the play was not liked, the answer was %v", err)
	}
	if got := thePlay(t, ctx, service, play.ID).LikedCount; got != 0 {
		t.Fatalf("the count of a play that is not liked went below zero: %d", got)
	}
}

// TestTheLikedPlaysOfAnAccountWalkTheMarks checks the list of the marks and the
// page of the Plays that are liked.
func TestTheLikedPlaysOfAnAccountWalkTheMarks(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	first := aPlay(t, ctx, service, alice, flash.Play{Title: "first", Summary: "alpha"})
	second := aPlay(t, ctx, service, alice, flash.Play{Title: "second", Summary: "beta"})
	third := aPlay(t, ctx, service, alice, flash.Play{Title: "third", Summary: "alpha beta"})

	for _, play := range []*sqlc.Flash{first, second, third} {
		if err := service.Like(ctx, bob.ID, play.ID); err != nil {
			t.Fatalf("like the play %q: %v", play.Title, err)
		}
	}

	likes, err := service.LikesOfUser(ctx, bob.ID, flash.ListOptions{Limit: 10})
	if err != nil {
		t.Fatalf("read the likes: %v", err)
	}
	if len(likes) != 3 || likes[0].Flash.ID != third.ID || likes[2].Flash.ID != first.ID {
		t.Fatalf("the marks of the account are the three plays, newest mark first, the list answered %d", len(likes))
	}
	if likes[0].LikeID == "" {
		t.Fatal("the mark of a row names no identifier")
	}

	page, err := service.LikesOfUser(ctx, bob.ID, flash.ListOptions{Limit: 2})
	if err != nil {
		t.Fatalf("read the first page of the likes: %v", err)
	}
	if len(page) != 2 {
		t.Fatalf("the first page of the likes holds two marks, the page answered %d", len(page))
	}

	next, err := service.LikesOfUser(ctx, bob.ID, flash.ListOptions{Limit: 2, UntilID: &page[1].LikeID})
	if err != nil {
		t.Fatalf("read the next page of the likes: %v", err)
	}
	if len(next) != 1 || next[0].Flash.ID != first.ID {
		t.Fatalf("the next page of the likes holds the oldest mark, the page answered %d", len(next))
	}

	// Every word of the search has to be in the title or the summary of the
	// play the mark holds.
	found, err := service.LikesOfUser(ctx, bob.ID, flash.ListOptions{Limit: 10, Search: "alpha beta"})
	if err != nil {
		t.Fatalf("search the likes: %v", err)
	}
	if len(found) != 1 || found[0].Flash.ID != third.ID {
		t.Fatalf("the search of the likes answered %d marks, and the play that holds both words is the third", len(found))
	}

	liked, err := service.LikedAmong(ctx, bob.ID, []string{first.ID, third.ID})
	if err != nil {
		t.Fatalf("read the marks among the plays: %v", err)
	}
	if !liked[first.ID] || !liked[third.ID] {
		t.Fatalf("the marks among the plays answer the plays that are liked, the answer was %v", liked)
	}
	none, err := service.LikedAmong(ctx, alice.ID, []string{first.ID})
	if err != nil {
		t.Fatalf("read the marks of another account: %v", err)
	}
	if none[first.ID] {
		t.Fatal("the account that wrote the play is answered as one that liked it")
	}
}

// TestTheFeaturedPlaysAreTheLikedPublicOnes checks the page the instance
// features.
func TestTheFeaturedPlaysAreTheLikedPublicOnes(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	carol := anAccount(t, ctx, pool, "carol")

	unliked := aPlay(t, ctx, service, alice, flash.Play{Title: "unliked"})
	likedOnce := aPlay(t, ctx, service, alice, flash.Play{Title: "liked once"})
	likedTwice := aPlay(t, ctx, service, alice, flash.Play{Title: "liked twice"})
	private := aPlay(t, ctx, service, alice, flash.Play{Title: "private", Visibility: flash.VisibilityPrivate})

	if err := service.Like(ctx, bob.ID, likedOnce.ID); err != nil {
		t.Fatalf("like the play: %v", err)
	}
	for _, account := range []*sqlc.User{bob, carol} {
		if err := service.Like(ctx, account.ID, likedTwice.ID); err != nil {
			t.Fatalf("like the play: %v", err)
		}
	}
	if err := service.Like(ctx, bob.ID, private.ID); err != nil {
		t.Fatalf("like the private play: %v", err)
	}

	featured, err := service.Featured(ctx, flash.FeaturedOptions{Limit: 10})
	if err != nil {
		t.Fatalf("read the featured plays: %v", err)
	}
	if got := titles(featured); len(got) != 2 || got[0] != "liked twice" || got[1] != "liked once" {
		t.Fatalf("the featured plays are the liked public ones, most liked first, the page answered %v", got)
	}

	skipped, err := service.Featured(ctx, flash.FeaturedOptions{Limit: 10, Offset: 1})
	if err != nil {
		t.Fatalf("read the second play of the featured plays: %v", err)
	}
	if got := titles(skipped); len(got) != 1 || got[0] != "liked once" {
		t.Fatalf("the offset skipped the most liked play, the page answered %v", got)
	}

	if unliked.LikedCount != 0 {
		t.Fatalf("a play nobody liked is counted as liked: %d", unliked.LikedCount)
	}
}

// TestTheSearchKeepsThePublicPlaysOfEveryWord checks the search of the Plays.
func TestTheSearchKeepsThePublicPlaysOfEveryWord(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")

	aPlay(t, ctx, service, alice, flash.Play{Title: "alpha", Summary: "one"})
	both := aPlay(t, ctx, service, alice, flash.Play{Title: "alpha beta", Summary: "two"})
	aPlay(t, ctx, service, alice, flash.Play{Title: "beta", Summary: "three"})
	aPlay(t, ctx, service, alice, flash.Play{Title: "alpha beta", Summary: "four", Visibility: flash.VisibilityPrivate})
	aPlay(t, ctx, service, alice, flash.Play{Title: "100% sure", Summary: "five"})

	one, err := service.Search(ctx, "alpha", flash.ListOptions{Limit: 10})
	if err != nil {
		t.Fatalf("search the plays: %v", err)
	}
	if len(one) != 2 {
		t.Fatalf("the public plays that hold the word are two, the search answered %v", titles(one))
	}

	every, err := service.Search(ctx, "alpha beta", flash.ListOptions{Limit: 10})
	if err != nil {
		t.Fatalf("search the plays: %v", err)
	}
	if len(every) != 1 || every[0].ID != both.ID {
		t.Fatalf("the public play that holds both words is one, the search answered %v", titles(every))
	}

	// The character that a pattern of the database reads is a character of the
	// search, not a wildcard.
	pattern, err := service.Search(ctx, "%", flash.ListOptions{Limit: 10})
	if err != nil {
		t.Fatalf("search the plays: %v", err)
	}
	for _, play := range pattern {
		if play.Title != "100% sure" {
			t.Fatalf("the search of the percent sign answered the play %q", play.Title)
		}
	}
	if len(pattern) != 1 {
		t.Fatalf("the search of the percent sign answers the play that holds it, the search answered %v", titles(pattern))
	}

	none, err := service.Search(ctx, "gamma", flash.ListOptions{Limit: 10})
	if err != nil {
		t.Fatalf("search the plays: %v", err)
	}
	if len(none) != 0 {
		t.Fatalf("the search of a word no play holds answered %v", titles(none))
	}
}

// TestAPlayIsDeletedWithTheMarksOfTheAccounts checks that the marks of a Play go
// with it.
func TestAPlayIsDeletedWithTheMarksOfTheAccounts(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	play := aPlay(t, ctx, service, alice, flash.Play{Title: "a play"})
	if err := service.Like(ctx, bob.ID, play.ID); err != nil {
		t.Fatalf("like the play: %v", err)
	}

	if err := service.Delete(ctx, play.ID); err != nil {
		t.Fatalf("delete the play: %v", err)
	}
	if found, err := service.Find(ctx, play.ID); err != nil || found != nil {
		t.Fatalf("the play is deleted, the answer was %v, %v", found, err)
	}

	likes, err := service.LikesOfUser(ctx, bob.ID, flash.ListOptions{Limit: 10})
	if err != nil {
		t.Fatalf("read the likes: %v", err)
	}
	if len(likes) != 0 {
		t.Fatalf("the marks of a deleted play are left, the list answered %d", len(likes))
	}
}
