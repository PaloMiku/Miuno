//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package discovery_test

import (
	"context"
	_ "embed"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/discovery"
	"github.com/PaloMiku/miuno/internal/core/featured"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/dbtest_test/anAccount-01.sql
var sqlFixturedbtesttestanAccount01 string

//go:embed testdata/sql/dbtest_test/aNoteAt-01.sql
var sqlFixturedbtesttestaNoteAt01 string

//go:embed testdata/sql/dbtest_test/aNoteWithTags-01.sql
var sqlFixturedbtesttestaNoteWithTags01 string

//go:embed testdata/sql/dbtest_test/theInstanceFederates-01.sql
var sqlFixturedbtesttesttheInstanceFederates01 string

//go:embed testdata/sql/dbtest_test/TestTheFeedLeavesTheRepliesOut-01.sql
var sqlFixturedbtesttestTestTheFeedLeavesTheRepliesOut01 string

//go:embed testdata/sql/dbtest_test/TestTheVisitorReadsTheNotesOfTheOtherInstancesOnlyWhenTheInstanceSaysSo-01.sql
var sqlFixturedbtesttestTestTheVisitorReadsTheNotesOfTheOtherInstancesOnlyWhenTheInstanceSaysSo01 string

//go:embed testdata/sql/dbtest_test/TestTheFeedLeavesTheNotesOfTheMutedAndTheBlockedAccountsOut-01.sql
var sqlFixturedbtesttestTestTheFeedLeavesTheNotesOfTheMutedAndTheBlockedAccountsOut01 string

//go:embed testdata/sql/dbtest_test/TestTheFeedLeavesTheNotesOfTheMutedAndTheBlockedAccountsOut-02.sql
var sqlFixturedbtesttestTestTheFeedLeavesTheNotesOfTheMutedAndTheBlockedAccountsOut02 string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// anAccount writes an account down and answers with it. An account of
// another instance carries the host of that instance.
func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, name, host string) *sqlc.User {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestanAccount01, id, name, host); err != nil {
		t.Fatalf("write the account %s: %v", name, err)
	}

	account, err := user.NewService(pool, sqlc.New(pool), &config.Config{}).FindByID(ctx, id)
	if err != nil {
		t.Fatalf("read the account %s: %v", name, err)
	}
	return account
}

// aNote writes a public note down. A note of another instance carries the host
// of that instance and the reactions it holds.
func aNote(t *testing.T, ctx context.Context, pool *db.Pool, author *sqlc.User, text string, reactions int) *sqlc.Note {
	t.Helper()

	return aNoteAt(t, ctx, pool, author, text, reactions, 0)
}

// aNoteAt writes a public note down that was written the given time ago.
//
// The identifier of a note holds the moment it was written, so a note that is
// older than the window of the hot view is one that the view does not rank.
func aNoteAt(t *testing.T, ctx context.Context, pool *db.Pool, author *sqlc.User, text string, reactions int, age time.Duration) *sqlc.Note {
	t.Helper()

	id := mid.AID(time.Now().Add(-age))
	uri := ""
	if author.Host != nil {
		uri = "https://" + *author.Host + "/notes/" + id
	}
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestaNoteAt01,
		id, author.ID, text, uri, author.Host, reactions); err != nil {
		t.Fatalf("write the note of %s: %v", author.Username, err)
	}

	written, err := sqlc.New(pool).NoteOfID(ctx, id)
	if err != nil {
		t.Fatalf("read the note of %s: %v", author.Username, err)
	}
	return &written
}

// aNoteWithTags writes a public note down that carries the given hashtags.
func aNoteWithTags(t *testing.T, ctx context.Context, pool *db.Pool, author *sqlc.User, text string, tags []string) *sqlc.Note {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestaNoteWithTags01, id, author.ID, text, tags); err != nil {
		t.Fatalf("write the note of %s: %v", author.Username, err)
	}

	written, err := sqlc.New(pool).NoteOfID(ctx, id)
	if err != nil {
		t.Fatalf("read the note of %s: %v", author.Username, err)
	}
	return &written
}

// theInstanceFederates makes the instance federate with the other instances
// and show what they sent to a visitor, so that the notes that came to it are
// not left out of the feed.
//
// The instance shows the notes of the other instances to its visitors only
// when it says so, and a visitor that may not read them sees the notes of
// this instance only.
func theInstanceFederates(t *testing.T, ctx context.Context, pool *db.Pool) {
	t.Helper()

	// The settings of the instance live in the memory of the process, and a
	// test that asks for them after another test emptied the table would
	// read the settings of that other test. The settings are taken out of the
	// memory first, so that the row of this test is written and read.
	meta.Forget()
	if _, err := meta.Load(ctx, pool); err != nil {
		t.Fatalf("read the settings of the instance: %v", err)
	}
	if _, err := pool.Exec(ctx, sqlFixturedbtesttesttheInstanceFederates01); err != nil {
		t.Fatalf("write the settings of the instance: %v", err)
	}
	meta.Forget()
}

func ids(notes []*sqlc.Note) map[string]bool {
	out := map[string]bool{}
	for _, n := range notes {
		out[n.ID] = true
	}
	return out
}

// TestTheSliceOfTheInstanceTellsTheNotesOfThisInstanceFromTheOnesOfTheOther
// checks that the slice of the feed says where a note comes from.
func TestTheSliceOfTheInstanceTellsTheNotesOfThisInstanceFromTheOnesOfTheOther(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	theInstanceFederates(t, ctx, pool)
	alice := anAccount(t, ctx, pool, "alice", "")
	carol := anAccount(t, ctx, pool, "carol", "remote.example")

	local := aNote(t, ctx, pool, alice, "a note of this instance", 0)
	remote := aNote(t, ctx, pool, carol, "a note of the other instance", 0)

	service := discovery.NewService(pool, sqlc.New(pool), &config.Config{})

	localOnly, err := service.Notes(ctx, nil, discovery.Options{
		View:   discovery.ViewLatest,
		Origin: discovery.OriginLocal,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("read the feed of this instance: %v", err)
	}
	found := ids(localOnly)
	if !found[local.ID] {
		t.Fatal("the feed of this instance lost the note of this instance")
	}
	if found[remote.ID] {
		t.Fatal("the feed of this instance holds the note of the other instance")
	}

	remoteOnly, err := service.Notes(ctx, nil, discovery.Options{
		View:   discovery.ViewLatest,
		Origin: discovery.OriginRemote,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("read the feed of the other instances: %v", err)
	}
	found = ids(remoteOnly)
	if !found[remote.ID] {
		t.Fatal("the feed of the other instances lost the note of the other instance")
	}
	if found[local.ID] {
		t.Fatal("the feed of the other instances holds the note of this instance")
	}

	combined, err := service.Notes(ctx, nil, discovery.Options{
		View:   discovery.ViewLatest,
		Origin: discovery.OriginCombined,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("read the feed of the whole instance: %v", err)
	}
	found = ids(combined)
	if !found[local.ID] || !found[remote.ID] {
		t.Fatal("the feed of the whole instance lost a note")
	}
}

// TestTheHotViewHoldsTheNoteWithTheMostReactionsFirst checks that the hot
// view ranks the notes by their score, and that the note of the instance
// stands next to the note of the other instance.
func TestTheHotViewHoldsTheNoteWithTheMostReactionsFirst(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice", "")
	bob := anAccount(t, ctx, pool, "bob", "")

	cold := aNote(t, ctx, pool, alice, "a note nobody reacted to", 0)
	hot := aNote(t, ctx, pool, bob, "a note many people reacted to", 12)

	service := discovery.NewService(pool, sqlc.New(pool), &config.Config{})

	notes, err := service.Notes(ctx, nil, discovery.Options{
		View:   discovery.ViewHot,
		Origin: discovery.OriginCombined,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("read the hot feed: %v", err)
	}
	if len(notes) == 0 {
		t.Fatal("the hot feed holds no note")
	}
	if notes[0].ID != hot.ID {
		t.Fatalf("the hot feed holds the note %q first, the note with the reactions is %q", notes[0].ID, hot.ID)
	}
	found := ids(notes)
	if !found[cold.ID] {
		t.Fatal("the hot feed lost the note that nobody reacted to")
	}
}

// TestTheFeedLeavesTheRepliesOut checks that the feed holds the notes that
// stand on their own: a reply is a part of a conversation.
func TestTheFeedLeavesTheRepliesOut(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice", "")

	note := aNote(t, ctx, pool, alice, "a note of this instance", 0)
	reply := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestTheFeedLeavesTheRepliesOut01, reply, alice.ID, note.ID); err != nil {
		t.Fatalf("write the reply: %v", err)
	}

	service := discovery.NewService(pool, sqlc.New(pool), &config.Config{})

	notes, err := service.Notes(ctx, nil, discovery.Options{
		View:   discovery.ViewLatest,
		Origin: discovery.OriginCombined,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("read the feed: %v", err)
	}
	found := ids(notes)
	if !found[note.ID] {
		t.Fatal("the feed lost the note")
	}
	if found[reply] {
		t.Fatal("the feed holds the reply")
	}
}

// TestTheTopicNarrowsTheFeedToTheNotesThatCarryIt checks that the topic of
// the feed holds the notes that carry the topic in their hashtags, and that
// the notes of the other topics are left out of it.
//
// The topic narrows every view of the feed the same way, so that a reader
// that chose a topic reads the topic and not the whole of the instance.
func TestTheTopicNarrowsTheFeedToTheNotesThatCarryIt(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice", "")
	bob := anAccount(t, ctx, pool, "bob", "")

	tagged := aNoteWithTags(t, ctx, pool, alice, "a note of the topic", []string{"misskey"})
	other := aNoteWithTags(t, ctx, pool, bob, "a note of another topic", []string{"golang"})

	service := discovery.NewService(pool, sqlc.New(pool), &config.Config{})

	tag := "misskey"
	for _, view := range []discovery.View{discovery.ViewLatest, discovery.ViewHot} {
		notes, err := service.Notes(ctx, nil, discovery.Options{
			View:   view,
			Origin: discovery.OriginCombined,
			Limit:  10,
			Tag:    &tag,
		})
		if err != nil {
			t.Fatalf("read the feed of the topic: %v", err)
		}
		found := ids(notes)
		if !found[tagged.ID] {
			t.Fatalf("the feed of the topic lost the note that carries it")
		}
		if found[other.ID] {
			t.Fatalf("the feed of the topic holds the note of another topic")
		}
	}

	// The feed of the whole of the instance holds both of the notes.
	notes, err := service.Notes(ctx, nil, discovery.Options{
		View:   discovery.ViewLatest,
		Origin: discovery.OriginCombined,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("read the feed of the whole instance: %v", err)
	}
	found := ids(notes)
	if !found[tagged.ID] || !found[other.ID] {
		t.Fatal("the feed of the whole instance lost a note")
	}
}

// TestTheVisitorReadsTheNotesOfTheOtherInstancesOnlyWhenTheInstanceSaysSo
// checks that the feed of a visitor holds the notes of the other instances
// only when the instance lets its visitors read them.
//
// The notes of the other instances are the notes this instance knows, and an
// instance that hides them from its visitors does not tell them that they
// exist.
func TestTheVisitorReadsTheNotesOfTheOtherInstancesOnlyWhenTheInstanceSaysSo(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	theInstanceFederates(t, ctx, pool)
	carol := anAccount(t, ctx, pool, "carol", "remote.example")

	remote := aNote(t, ctx, pool, carol, "a note of the other instance", 0)

	service := discovery.NewService(pool, sqlc.New(pool), &config.Config{})

	notes, err := service.Notes(ctx, nil, discovery.Options{
		View:   discovery.ViewLatest,
		Origin: discovery.OriginCombined,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("read the feed: %v", err)
	}
	if !ids(notes)[remote.ID] {
		t.Fatal("the feed of the visitor lost the note of the other instance")
	}

	// The instance hides the notes of the other instances from its visitors.
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestTheVisitorReadsTheNotesOfTheOtherInstancesOnlyWhenTheInstanceSaysSo01); err != nil {
		t.Fatalf("write the settings of the instance: %v", err)
	}
	meta.Forget()

	notes, err = service.Notes(ctx, nil, discovery.Options{
		View:   discovery.ViewLatest,
		Origin: discovery.OriginCombined,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("read the feed of the visitor: %v", err)
	}
	if ids(notes)[remote.ID] {
		t.Fatal("the feed of the visitor holds the note of the other instance")
	}
}

// TestTheRulesOfTheFeedHoldToTheWholeOfTheFeed checks that the pages of the
// feed follow one another without a gap.
//
// The rules of the feed are held to the whole of the notes the view reads and
// not to a page of them, so that an account holds two notes of the whole of
// the feed and not two notes of every page of it. A rule that depends on the
// page would let an account take a page of the feed over and over again.
func TestTheRulesOfTheFeedHoldToTheWholeOfTheFeed(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice", "")
	bob := anAccount(t, ctx, pool, "bob", "")

	// The note of bob is the oldest one, and the three notes of alice are the
	// newest ones.
	bobs := aNote(t, ctx, pool, bob, "a note of bob", 0)
	oldest := aNote(t, ctx, pool, alice, "the oldest note of alice", 0)
	middle := aNote(t, ctx, pool, alice, "the middle note of alice", 0)
	newest := aNote(t, ctx, pool, alice, "the newest note of alice", 0)

	service := discovery.NewService(pool, sqlc.New(pool), &config.Config{})

	counts := map[string]int{}
	seen := map[string]bool{}
	var until *string
	for page := 0; page < 10; page++ {
		notes, err := service.Notes(ctx, nil, discovery.Options{
			View:    discovery.ViewLatest,
			Origin:  discovery.OriginCombined,
			Limit:   2,
			UntilID: until,
		})
		if err != nil {
			t.Fatalf("read the page of the feed: %v", err)
		}
		if len(notes) == 0 {
			break
		}

		oldestOfPage := notes[0].ID
		for _, n := range notes {
			if seen[n.ID] {
				t.Fatalf("the note %q is in two pages of the feed", n.ID)
			}
			seen[n.ID] = true
			counts[n.UserID]++
			if n.ID < oldestOfPage {
				oldestOfPage = n.ID
			}
		}
		until = &oldestOfPage
	}

	if counts[alice.ID] > 2 {
		t.Fatalf("the feed holds %d notes of alice, at most 2 are allowed", counts[alice.ID])
	}
	if !seen[bobs.ID] {
		t.Fatal("the feed lost the note of bob")
	}
	if !seen[newest.ID] || !seen[middle.ID] {
		t.Fatal("the feed lost a note of alice")
	}
	if seen[oldest.ID] {
		t.Fatal("the feed holds the third note of alice")
	}
}

// TestTheFeedLeavesTheNotesOfTheMutedAndTheBlockedAccountsOut checks that
// the ranking of the instance is held to the rules of the caller.
//
// The ranking of the instance holds the notes of every account, and a caller
// reads neither the notes of the accounts it muted nor the notes of the
// accounts that blocked it.
//
// The rules are the ones of the upstream QueryService: the notes of the
// accounts that muted the caller are left out of the lists of notes, and so
// are the notes of the accounts that blocked the caller.
func TestTheFeedLeavesTheNotesOfTheMutedAndTheBlockedAccountsOut(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice", "")
	bob := anAccount(t, ctx, pool, "bob", "")
	carol := anAccount(t, ctx, pool, "carol", "")

	featured.DefaultStore.Reset()
	t.Cleanup(featured.DefaultStore.Reset)

	aliceNote := aNote(t, ctx, pool, alice, "a note of alice", 0)
	bobNote := aNote(t, ctx, pool, bob, "a note of bob", 0)
	carolNote := aNote(t, ctx, pool, carol, "a note of carol", 0)

	featured.DefaultStore.Update(featured.GlobalNotesRanking(), aliceNote.ID, 30, featured.GlobalNotesRankingWindow)
	featured.DefaultStore.Update(featured.GlobalNotesRanking(), bobNote.ID, 20, featured.GlobalNotesRankingWindow)
	featured.DefaultStore.Update(featured.GlobalNotesRanking(), carolNote.ID, 10, featured.GlobalNotesRankingWindow)

	// Alice mutes bob.
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestTheFeedLeavesTheNotesOfTheMutedAndTheBlockedAccountsOut01, mid.AID(time.Now()), alice.ID, bob.ID); err != nil {
		t.Fatalf("mute the account of bob: %v", err)
	}
	// Carol blocks alice.
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestTheFeedLeavesTheNotesOfTheMutedAndTheBlockedAccountsOut02, mid.AID(time.Now()), carol.ID, alice.ID); err != nil {
		t.Fatalf("block the account of alice: %v", err)
	}

	service := discovery.NewService(pool, sqlc.New(pool), &config.Config{})

	for _, view := range []discovery.View{discovery.ViewFeatured, discovery.ViewLatest} {
		notes, err := service.Notes(ctx, alice, discovery.Options{
			View:   view,
			Origin: discovery.OriginCombined,
			Limit:  10,
		})
		if err != nil {
			t.Fatalf("read the feed of the view %q: %v", view, err)
		}

		found := ids(notes)
		if !found[aliceNote.ID] {
			t.Fatalf("the feed of the view %q lost the note of the caller", view)
		}
		if found[bobNote.ID] {
			t.Fatalf("the feed of the view %q holds the note of a muted account", view)
		}
		if found[carolNote.ID] {
			t.Fatalf("the feed of the view %q holds the note of a blocked account", view)
		}
	}
}

// TestTheHotViewFallsBackToTheNewestNotesOfTheInstance checks that the hot
// view shows a feed of an instance that holds nothing to rank.
//
// The window of the hot view holds the notes of the last seven days, and an
// instance that has not been written to for a while holds none of them, and
// the view falls back to the newest notes of the instance so that it is not
// empty. The view of the notes the instance highlights falls back to the hot
// view and holds the same notes.
func TestTheHotViewFallsBackToTheNewestNotesOfTheInstance(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice", "")

	old := aNoteAt(t, ctx, pool, alice, "an old note of this instance", 0, 30*24*time.Hour)

	service := discovery.NewService(pool, sqlc.New(pool), &config.Config{})

	for _, view := range []discovery.View{discovery.ViewHot, discovery.ViewFeatured} {
		notes, err := service.Notes(ctx, nil, discovery.Options{
			View:   view,
			Origin: discovery.OriginCombined,
			Limit:  10,
		})
		if err != nil {
			t.Fatalf("read the feed of the view %q: %v", view, err)
		}
		if !ids(notes)[old.ID] {
			t.Fatalf("the feed of the view %q holds no note of an instance that has nothing to rank", view)
		}
	}
}
