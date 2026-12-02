//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package userlist_test

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/blocking"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/timeline"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/core/userlist"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/dbtest_test/anAccount-01.sql
var sqlFixturedbtesttestanAccount01 string

//go:embed testdata/sql/dbtest_test/aChannel-01.sql
var sqlFixturedbtesttestaChannel01 string

//go:embed testdata/sql/dbtest_test/count-memberships.sql
var countMembershipsSQL string

//go:embed testdata/sql/dbtest_test/count-favorites.sql
var countFavoritesSQL string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// aService returns the service of the lists of the instance.
func aService(pool *db.Pool) *userlist.Service {
	return userlist.NewService(pool, sqlc.New(pool), &config.Config{})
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

// aChannel writes a channel down and answers with its identifier.
func aChannel(t *testing.T, ctx context.Context, pool *db.Pool, name string) string {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestaChannel01, id, name); err != nil {
		t.Fatalf("write the channel %s: %v", name, err)
	}
	return id
}

// aNote writes a note of the account down.
func aNote(t *testing.T, ctx context.Context, pool *db.Pool, author *sqlc.User, text string, opts note.CreateOptions) *sqlc.Note {
	t.Helper()

	opts.Text = &text
	written, err := note.NewService(pool, sqlc.New(pool), &config.Config{}).Create(ctx, author, opts)
	if err != nil {
		t.Fatalf("write the note of %s: %v", author.Username, err)
	}
	return written
}

// count answers with the number of the rows of a query.
func count(t *testing.T, ctx context.Context, pool *db.Pool, query string, args ...any) int {
	t.Helper()

	var got int
	if err := pool.QueryRow(ctx, query, args...).Scan(&got); err != nil {
		t.Fatalf("count with %q: %v", query, err)
	}
	return got
}

// TestTheTimelineOfAListHoldsTheNotesOfItsMembers checks the filter of the
// timeline of a list: the notes of the members, and their replies only when
// the membership keeps them or when the reply is for the reader.
//
// The filter is the one of the upstream notes/user-list-timeline endpoint, and
// the third case is the one a hand written query loses: a reply to the reader
// is in the timeline whatever the membership says, because the reader is named
// by it.
func TestTheTimelineOfAListHoldsTheNotesOfItsMembers(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	carol := anAccount(t, ctx, pool, "carol")
	dave := anAccount(t, ctx, pool, "dave")
	service := aService(pool)

	list, err := service.Create(ctx, alice, "the people I read", 10)
	if err != nil {
		t.Fatalf("write the list: %v", err)
	}
	if err := service.Push(ctx, alice, list, bob, false, 50); err != nil {
		t.Fatalf("push the account whose replies stay out: %v", err)
	}
	if err := service.Push(ctx, alice, list, carol, true, 50); err != nil {
		t.Fatalf("push the account whose replies are kept: %v", err)
	}

	channel := aChannel(t, ctx, pool, "a channel")
	noteOfAlice := aNote(t, ctx, pool, alice, "a note of the reader", note.CreateOptions{})
	noteOfDave := aNote(t, ctx, pool, dave, "a note of an account that is not a member", note.CreateOptions{})
	noteOfBob := aNote(t, ctx, pool, bob, "a note of a member", note.CreateOptions{})

	toTheReader := aNote(t, ctx, pool, bob, "a reply to the reader", note.CreateOptions{ReplyID: &noteOfAlice.ID})
	toThemselves := aNote(t, ctx, pool, bob, "a reply to themselves", note.CreateOptions{ReplyID: &noteOfBob.ID})
	toAnother := aNote(t, ctx, pool, bob, "a reply to another account", note.CreateOptions{ReplyID: &noteOfDave.ID})
	ofCarol := aNote(t, ctx, pool, carol, "a reply of the account whose replies are kept", note.CreateOptions{ReplyID: &noteOfDave.ID})
	inAChannel := aNote(t, ctx, pool, bob, "a note of a channel", note.CreateOptions{ChannelID: &channel})

	rows, err := timeline.NewService(pool, sqlc.New(pool), &config.Config{}).UserList(ctx, alice, list.ID, timeline.Options{Limit: 50})
	if err != nil {
		t.Fatalf("read the timeline of the list: %v", err)
	}

	ids := map[string]bool{}
	for _, row := range rows {
		ids[row.ID] = true
	}

	for _, want := range []*sqlc.Note{noteOfBob, toTheReader, toThemselves, ofCarol} {
		if !ids[want.ID] {
			t.Fatalf("the timeline of the list lost %q", *want.Text)
		}
	}
	for _, unwanted := range []*sqlc.Note{toAnother, inAChannel, noteOfDave, noteOfAlice} {
		if ids[unwanted.ID] {
			t.Fatalf("the timeline of the list holds %q", *unwanted.Text)
		}
	}
}

// TestACopiedPublicListKeepsTheMembersAndTheirReplies checks that copying a
// public list copies the members and what each membership says about the
// replies of its account.
func TestACopiedPublicListKeepsTheMembersAndTheirReplies(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	carol := anAccount(t, ctx, pool, "carol")
	service := aService(pool)

	source, err := service.Create(ctx, alice, "a public list", 10)
	if err != nil {
		t.Fatalf("write the source list: %v", err)
	}
	if err := service.Push(ctx, alice, source, bob, true, 50); err != nil {
		t.Fatalf("push the account whose replies are kept: %v", err)
	}
	if err := service.Push(ctx, alice, source, carol, false, 50); err != nil {
		t.Fatalf("push the account whose replies stay out: %v", err)
	}

	// A private list is not copied, which is what the endpoint answers with
	// NO_SUCH_LIST.
	if _, err := service.CreateFromPublic(ctx, bob, "a copy", source.ID, 10, 50); !errors.Is(err, userlist.ErrNoSuchList) {
		t.Fatalf("a private list was copied: %v", err)
	}

	isPublic := true
	if _, err := service.Update(ctx, alice.ID, source.ID, nil, &isPublic); err != nil {
		t.Fatalf("publish the source list: %v", err)
	}

	copied, err := service.CreateFromPublic(ctx, bob, "a copy", source.ID, 10, 50)
	if err != nil {
		t.Fatalf("copy the public list: %v", err)
	}

	memberships, err := service.Memberships(ctx, copied.ID, userlist.Page{Limit: 50})
	if err != nil {
		t.Fatalf("read the members of the copy: %v", err)
	}
	if len(memberships) != 2 {
		t.Fatalf("the copy holds %d members, want 2", len(memberships))
	}

	replies := map[string]bool{}
	for _, membership := range memberships {
		replies[membership.UserID] = membership.WithReplies
	}
	if !replies[bob.ID] {
		t.Fatal("the copy lost the account whose replies the source kept")
	}
	if replies[carol.ID] {
		t.Fatal("the copy kept the replies of the account whose replies the source left out")
	}
}

// TestTheListOfAnotherAccountIsNotThere checks that a list is read through its
// owner: the identifier of a list of another account is not a list the caller
// may read, change or delete.
func TestTheListOfAnotherAccountIsNotThere(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	service := aService(pool)

	list, err := service.Create(ctx, alice, "a list of alice", 10)
	if err != nil {
		t.Fatalf("write the list: %v", err)
	}

	if _, err := service.OfOwner(ctx, bob.ID, list.ID); !errors.Is(err, userlist.ErrNoSuchList) {
		t.Fatalf("the list of another account was read: %v", err)
	}
	name := "renamed"
	if _, err := service.Update(ctx, bob.ID, list.ID, &name, nil); !errors.Is(err, userlist.ErrNoSuchList) {
		t.Fatalf("the list of another account was changed: %v", err)
	}
	if err := service.Delete(ctx, bob.ID, list.ID); !errors.Is(err, userlist.ErrNoSuchList) {
		t.Fatalf("the list of another account was deleted: %v", err)
	}

	kept, err := service.OfOwner(ctx, alice.ID, list.ID)
	if err != nil {
		t.Fatalf("read the list of the owner: %v", err)
	}
	if kept.Name != "a list of alice" {
		t.Fatalf("the list is named %q, want the name it had", kept.Name)
	}
}

// TestAnAccountThatBlocksTheOwnerIsNotPushed checks that an account that
// blocks the owner of a list is not added to it, and that the account that is
// a member already is not added twice.
func TestAnAccountThatBlocksTheOwnerIsNotPushed(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	service := aService(pool)

	list, err := service.Create(ctx, alice, "a list", 10)
	if err != nil {
		t.Fatalf("write the list: %v", err)
	}

	if err := blocking.NewService(pool, sqlc.New(pool), &config.Config{}).Block(ctx, bob, alice); err != nil {
		t.Fatalf("write the block: %v", err)
	}
	if err := service.Push(ctx, alice, list, bob, false, 50); !errors.Is(err, userlist.ErrBlockedByTarget) {
		t.Fatalf("an account that blocks the owner was pushed: %v", err)
	}

	carol := anAccount(t, ctx, pool, "carol")
	if err := service.Push(ctx, alice, list, carol, false, 50); err != nil {
		t.Fatalf("push the account: %v", err)
	}
	if err := service.Push(ctx, alice, list, carol, false, 50); !errors.Is(err, userlist.ErrAlreadyMember) {
		t.Fatalf("the account was pushed twice: %v", err)
	}
}

// TestTheLimitsOfTheRoleAreRead checks that the number of lists an account may
// own and the number of members a list may hold are the limits the caller
// hands in, which are the ones of the role of the owner.
func TestTheLimitsOfTheRoleAreRead(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	carol := anAccount(t, ctx, pool, "carol")
	service := aService(pool)

	list, err := service.Create(ctx, alice, "the only list", 1)
	if err != nil {
		t.Fatalf("write the list within the limit: %v", err)
	}
	if _, err := service.Create(ctx, alice, "a list too many", 1); !errors.Is(err, userlist.ErrTooManyLists) {
		t.Fatalf("the account owned a list above its limit: %v", err)
	}

	if err := service.Push(ctx, alice, list, bob, false, 1); err != nil {
		t.Fatalf("push the member within the limit: %v", err)
	}
	if err := service.Push(ctx, alice, list, carol, false, 1); !errors.Is(err, userlist.ErrTooManyMembers) {
		t.Fatalf("the list held a member above its limit: %v", err)
	}
}

// TestTheMembershipRulesOfAList checks the read the stream of a list makes:
// every member and whether the replies of that member belong to the timeline.
func TestTheMembershipRulesOfAList(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	carol := anAccount(t, ctx, pool, "carol")
	service := aService(pool)

	list, err := service.Create(ctx, alice, "a list", 10)
	if err != nil {
		t.Fatalf("write the list: %v", err)
	}
	if err := service.Push(ctx, alice, list, bob, true, 50); err != nil {
		t.Fatalf("push the member with replies: %v", err)
	}
	if err := service.Push(ctx, alice, list, carol, false, 50); err != nil {
		t.Fatalf("push the member without replies: %v", err)
	}

	rules, err := service.MembershipRules(ctx, list.ID)
	if err != nil {
		t.Fatalf("read the membership rules: %v", err)
	}
	if !rules[bob.ID] {
		t.Error("the member that keeps its replies is read as one that does not")
	}
	if withReplies, member := rules[carol.ID]; !member || withReplies {
		t.Errorf("the member without replies is read as %v / %v", withReplies, member)
	}

	if err := service.Pull(ctx, list, bob); err != nil {
		t.Fatalf("pull the member: %v", err)
	}
	rules, err = service.MembershipRules(ctx, list.ID)
	if err != nil {
		t.Fatalf("read the membership rules after the removal: %v", err)
	}
	if _, member := rules[bob.ID]; member {
		t.Error("the member that was pulled is still in the rules")
	}
}

// TestDeletingAListTakesItsMembersAndItsFavorites checks that a deleted list
// leaves no membership and no favorite behind, which is what the foreign keys
// of the two tables say and what a reader of a stale row would not see.
func TestDeletingAListTakesItsMembersAndItsFavorites(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	service := aService(pool)

	list, err := service.Create(ctx, alice, "a list", 10)
	if err != nil {
		t.Fatalf("write the list: %v", err)
	}
	if err := service.Push(ctx, alice, list, bob, true, 50); err != nil {
		t.Fatalf("push the member: %v", err)
	}
	if err := service.Favorite(ctx, bob.ID, list.ID); err != nil {
		t.Fatalf("mark the list as a favorite: %v", err)
	}

	if err := service.Delete(ctx, alice.ID, list.ID); err != nil {
		t.Fatalf("delete the list: %v", err)
	}

	if got := count(t, ctx, pool, countMembershipsSQL, list.ID); got != 0 {
		t.Fatalf("%d memberships of the deleted list remain", got)
	}
	if got := count(t, ctx, pool, countFavoritesSQL, list.ID); got != 0 {
		t.Fatalf("%d favorites of the deleted list remain", got)
	}
}
