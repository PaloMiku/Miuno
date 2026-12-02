//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package page_test

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/page"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/dbtest_test/anAccount-01.sql
var sqlFixturedbtesttestanAccount01 string

//go:embed testdata/sql/dbtest_test/aNote-01.sql
var sqlFixturedbtesttestaNote01 string

//go:embed testdata/sql/dbtest_test/aProfile-01.sql
var sqlFixturedbtesttestaProfile01 string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// aService returns the service of the pages of the instance.
func aService(pool *db.Pool) *page.Service {
	return page.NewService(pool, sqlc.New(pool))
}

// anAccount writes an account down and answers with it.
func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, name string) *sqlc.User {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestanAccount01, id, name); err != nil {
		t.Fatalf("write the account %s: %v", name, err)
	}
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestaProfile01, id); err != nil {
		t.Fatalf("write the profile of %s: %v", name, err)
	}

	account, err := user.NewService(pool, sqlc.New(pool), &config.Config{}).FindByID(ctx, id)
	if err != nil {
		t.Fatalf("read the account %s: %v", name, err)
	}
	return account
}

// aNote writes a note down and answers with its identifier.
func aNote(t *testing.T, ctx context.Context, pool *db.Pool, owner *sqlc.User, text string) string {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestaNote01, id, owner.ID, text); err != nil {
		t.Fatalf("write the note: %v", err)
	}
	return id
}

// text answers with a pointer to the text.
func text(value string) *string {
	return &value
}

// aBody answers with the properties of a page of a title.
func aBody(name, title string) page.Body {
	return page.Body{
		Title:       title,
		Name:        name,
		Content:     []any{},
		Variables:   []any{},
		Script:      "",
		Font:        "sans-serif",
		AlignCenter: false,
	}
}

// aPage writes a page down and answers with it.
func aPage(t *testing.T, ctx context.Context, service *page.Service, owner *sqlc.User, body page.Body) *sqlc.Page {
	t.Helper()

	created, err := service.Create(ctx, owner.ID, body)
	if err != nil {
		t.Fatalf("write the page %q: %v", body.Name, err)
	}
	return created
}

// pageCount answers the count of the pages a note shows.
func pageCount(t *testing.T, ctx context.Context, pool *db.Pool, noteID string) int16 {
	t.Helper()

	note, err := sqlc.New(pool).NoteOfID(ctx, noteID)
	if err != nil {
		t.Fatalf("read the note: %v", err)
	}
	return note.PageCount
}

// TestAPageIsWrittenAndReadByItsIdentifier checks what a page keeps.
func TestAPageIsWrittenAndReadByItsIdentifier(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	body := aBody("about", "About Alice")
	body.Summary = text("the summary")
	body.Content = []any{map[string]any{"id": "block-1", "type": "text", "text": "hello"}}
	body.Variables = []any{map[string]any{"name": "name", "type": "string"}}
	body.Font = "serif"
	body.AlignCenter = true
	body.HideTitleWhenPinned = true
	created := aPage(t, ctx, service, alice, body)

	found, err := service.Find(ctx, created.ID)
	if err != nil {
		t.Fatalf("read the page: %v", err)
	}
	if found == nil {
		t.Fatalf("the page %s is not there", created.ID)
	}
	if found.Title != "About Alice" || found.Name != "about" || found.UserID != alice.ID {
		t.Fatalf("the page answered %q, %q and %s", found.Title, found.Name, found.UserID)
	}
	if found.Summary == nil || *found.Summary != "the summary" {
		t.Fatalf("the page answered the summary %v", found.Summary)
	}
	if found.Font != "serif" || !found.AlignCenter || !found.HideTitleWhenPinned {
		t.Fatalf("the page answered the font %q, the center %v and the hidden title %v", found.Font, found.AlignCenter, found.HideTitleWhenPinned)
	}
	if found.Visibility != sqlc.PageVisibilityEnumPublic {
		t.Fatalf("the page answered the visibility %q", found.Visibility)
	}

	byName, err := service.FindOfOwnerName(ctx, alice.ID, "about")
	if err != nil {
		t.Fatalf("read the page by its name: %v", err)
	}
	if byName == nil || byName.ID != created.ID {
		t.Fatalf("the page by its name is %v", byName)
	}
}

// TestAPageNameIsUniqueInItsAccount checks that two pages of one account may
// not share a name, while two accounts may each have a page of it.
func TestAPageNameIsUniqueInItsAccount(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	aPage(t, ctx, service, alice, aBody("about", "About Alice"))

	if _, err := service.Create(ctx, alice.ID, aBody("about", "Another")); !errors.Is(err, page.ErrNameTaken) {
		t.Fatalf("the second page of the name answered %v", err)
	}

	bPage := aPage(t, ctx, service, bob, aBody("about", "About Bob"))
	if bPage.UserID != bob.ID {
		t.Fatalf("the page of bob belongs to %s", bPage.UserID)
	}
}

// TestALikeCountsOncePerAccount checks the marks of a page and its count.
func TestALikeCountsOncePerAccount(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	created := aPage(t, ctx, service, alice, aBody("about", "About Alice"))

	if err := service.Like(ctx, alice.ID, created.ID); !errors.Is(err, page.ErrYourPage) {
		t.Fatalf("liking the page of the account answered %v", err)
	}

	if err := service.Like(ctx, bob.ID, created.ID); err != nil {
		t.Fatalf("like the page: %v", err)
	}
	if err := service.Like(ctx, bob.ID, created.ID); !errors.Is(err, page.ErrAlreadyLiked) {
		t.Fatalf("liking the page twice answered %v", err)
	}

	found, err := service.Find(ctx, created.ID)
	if err != nil {
		t.Fatalf("read the page: %v", err)
	}
	if found.LikedCount != 1 {
		t.Fatalf("the page counts %d likes", found.LikedCount)
	}

	liked, err := service.LikedAmong(ctx, bob.ID, []string{created.ID})
	if err != nil {
		t.Fatalf("read the marks: %v", err)
	}
	if !liked[created.ID] {
		t.Fatalf("the mark of bob is not there")
	}

	if err := service.Unlike(ctx, bob.ID, created.ID); err != nil {
		t.Fatalf("unlike the page: %v", err)
	}
	if err := service.Unlike(ctx, bob.ID, created.ID); !errors.Is(err, page.ErrNotLiked) {
		t.Fatalf("unliking the page twice answered %v", err)
	}

	found, err = service.Find(ctx, created.ID)
	if err != nil {
		t.Fatalf("read the page: %v", err)
	}
	if found.LikedCount != 0 {
		t.Fatalf("the page counts %d likes", found.LikedCount)
	}
}

// TestTheCountOfTheNotesOfAPageFollowsItsContent checks that the count of the
// notes a page shows follows the content, and counts a note once.
func TestTheCountOfTheNotesOfAPageFollowsItsContent(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	noteID := aNote(t, ctx, pool, alice, "a note")

	body := aBody("about", "About Alice")
	body.Content = []any{
		map[string]any{"id": "block-1", "type": "note", "note": noteID, "detailed": false},
		map[string]any{"id": "block-2", "type": "section", "title": "a section", "children": []any{
			map[string]any{"id": "block-3", "type": "note", "note": noteID, "detailed": false},
		}},
	}
	created := aPage(t, ctx, service, alice, body)

	if got := pageCount(t, ctx, pool, noteID); got != 1 {
		t.Fatalf("the note is shown by %d pages", got)
	}

	if err := service.Update(ctx, alice.ID, created.ID, page.Patch{
		ContentSet: true,
		Content:    []any{},
	}); err != nil {
		t.Fatalf("update the page: %v", err)
	}
	if got := pageCount(t, ctx, pool, noteID); got != 0 {
		t.Fatalf("the note is shown by %d pages", got)
	}
}

// TestDeletingAPageTakesItsMarksAndCountsAway checks the cascade of the page
// and the count of the notes it showed.
func TestDeletingAPageTakesItsMarksAndCountsAway(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	noteID := aNote(t, ctx, pool, alice, "a note")

	body := aBody("about", "About Alice")
	body.Content = []any{map[string]any{"id": "block-1", "type": "note", "note": noteID, "detailed": false}}
	created := aPage(t, ctx, service, alice, body)

	if err := service.Like(ctx, bob.ID, created.ID); err != nil {
		t.Fatalf("like the page: %v", err)
	}
	if err := service.Delete(ctx, created.ID); err != nil {
		t.Fatalf("delete the page: %v", err)
	}

	found, err := service.Find(ctx, created.ID)
	if err != nil {
		t.Fatalf("read the page: %v", err)
	}
	if found != nil {
		t.Fatalf("the page %s is still there", created.ID)
	}
	if got := pageCount(t, ctx, pool, noteID); got != 0 {
		t.Fatalf("the note is shown by %d pages", got)
	}

	liked, err := service.LikedAmong(ctx, bob.ID, []string{created.ID})
	if err != nil {
		t.Fatalf("read the marks: %v", err)
	}
	if liked[created.ID] {
		t.Fatalf("the mark of bob survived the page")
	}
}

// TestThePublicListAndTheFeaturedPagesHoldThePagesOfTheInstance checks the
// lists of the pages of an account and of the pages that were liked.
func TestThePublicListAndTheFeaturedPagesHoldThePagesOfTheInstance(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	carol := anAccount(t, ctx, pool, "carol")

	first := aPage(t, ctx, service, alice, aBody("first", "First"))
	second := aPage(t, ctx, service, alice, aBody("second", "Second"))

	for _, id := range []string{first.ID, second.ID} {
		if err := service.Like(ctx, bob.ID, id); err != nil {
			t.Fatalf("like the page: %v", err)
		}
	}
	third := aPage(t, ctx, service, carol, aBody("third", "Third"))

	public, err := service.OfOwner(ctx, alice.ID, true, page.ListOptions{Limit: 10})
	if err != nil {
		t.Fatalf("read the pages of the account: %v", err)
	}
	if len(public) != 2 {
		t.Fatalf("the account answered %d public pages", len(public))
	}

	featured, err := service.Featured(ctx)
	if err != nil {
		t.Fatalf("read the featured pages: %v", err)
	}
	if len(featured) != 2 {
		t.Fatalf("the instance featured %d pages", len(featured))
	}
	for _, found := range featured {
		if found.ID == third.ID {
			t.Fatalf("the page of carol has no like and is featured")
		}
	}
}

// TestAModeratorTakesThePageOfAnotherAccountAway checks the delete of a page
// by a moderator and the count of its notes.
func TestAModeratorTakesThePageOfAnotherAccountAway(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	moderator := anAccount(t, ctx, pool, "moderator")
	noteID := aNote(t, ctx, pool, alice, "a note")

	body := aBody("about", "About Alice")
	body.Content = []any{map[string]any{"id": "block-1", "type": "note", "note": noteID, "detailed": false}}
	created := aPage(t, ctx, service, alice, body)

	if err := service.DeleteByModerator(ctx, moderator.ID, created.ID, alice.Username); err != nil {
		t.Fatalf("delete the page as a moderator: %v", err)
	}

	found, err := service.Find(ctx, created.ID)
	if err != nil {
		t.Fatalf("read the page: %v", err)
	}
	if found != nil {
		t.Fatalf("the page %s is still there", created.ID)
	}
	if got := pageCount(t, ctx, pool, noteID); got != 0 {
		t.Fatalf("the note is shown by %d pages", got)
	}
}

// TestTheProfilePinsAPage checks the pinned page of a profile and its
// removal.
func TestTheProfilePinsAPage(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	pageService := aService(pool)
	userService := user.NewService(pool, sqlc.New(pool), &config.Config{}, user.WithPagePacker(pageService))

	alice := anAccount(t, ctx, pool, "alice")
	created := aPage(t, ctx, pageService, alice, aBody("about", "About Alice"))

	pinned, err := userService.Update(ctx, alice, user.UpdateOptions{PinnedPageID: user.Some(created.ID)})
	if err != nil {
		t.Fatalf("pin the page: %v", err)
	}
	if pinned["pinnedPageId"] != created.ID {
		t.Fatalf("the profile answers the page %v", pinned["pinnedPageId"])
	}
	packed, ok := pinned["pinnedPage"].(map[string]any)
	if !ok || packed["id"] != created.ID {
		t.Fatalf("the profile answers the page %v", pinned["pinnedPage"])
	}

	cleared, err := userService.Update(ctx, alice, user.UpdateOptions{PinnedPageID: user.Null[string]()})
	if err != nil {
		t.Fatalf("clear the pinned page: %v", err)
	}
	if cleared["pinnedPageId"] != nil || cleared["pinnedPage"] != nil {
		t.Fatalf("the profile still answers %v and %v", cleared["pinnedPageId"], cleared["pinnedPage"])
	}
}
