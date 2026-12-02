/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package discovery

import (
	"testing"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

func aNote(id, author, text string) *sqlc.Note {
	value := text
	return &sqlc.Note{ID: id, UserID: author, Text: &value}
}

func TestTheFeedHoldsTwoNotesOfOneAccountAtMost(t *testing.T) {
	notes := []*sqlc.Note{
		aNote("1", "alice", "one"),
		aNote("2", "alice", "two"),
		aNote("3", "alice", "three"),
		aNote("4", "bob", "four"),
		aNote("5", "carol", "five"),
	}

	got := notesOf(diversify(itemsOfNotes(notes), 10))

	counts := map[string]int{}
	for _, n := range got {
		counts[n.UserID]++
	}
	if counts["alice"] > maxNotesPerAuthor {
		t.Fatalf("the feed holds %d notes of alice, at most %d are allowed", counts["alice"], maxNotesPerAuthor)
	}
	if len(got) != 4 {
		t.Fatalf("the feed holds %d notes, 4 are expected", len(got))
	}
}

func TestTwoNotesOfOneAccountDoNotSitNextToEachOther(t *testing.T) {
	notes := []*sqlc.Note{
		aNote("1", "alice", "one"),
		aNote("2", "alice", "two"),
		aNote("3", "bob", "three"),
	}

	got := notesOf(separate(diversify(itemsOfNotes(notes), 10)))

	for i := 1; i < len(got); i++ {
		if got[i].UserID == got[i-1].UserID {
			t.Fatalf("the notes %d and %d of the feed are of the same account", i-1, i)
		}
	}
}

func TestANoteThatRepeatsTheTextOfAnotherNoteIsLeftOut(t *testing.T) {
	notes := []*sqlc.Note{
		aNote("1", "alice", "the same words"),
		aNote("2", "alice", "the same words"),
		aNote("3", "bob", "the same words"),
	}

	got := notesOf(diversify(itemsOfNotes(notes), 10))

	if len(got) != 2 {
		t.Fatalf("the feed holds %d notes, 2 are expected", len(got))
	}
	if got[0].ID != "1" || got[1].ID != "3" {
		t.Fatalf("the feed holds the notes %q and %q, %q and %q are expected", got[0].ID, got[1].ID, "1", "3")
	}
}

func TestTheFeedHoldsNoMoreNotesThanTheCallerAskedFor(t *testing.T) {
	notes := []*sqlc.Note{
		aNote("1", "alice", "one"),
		aNote("2", "bob", "two"),
		aNote("3", "carol", "three"),
	}

	got := notesOf(diversify(itemsOfNotes(notes), 2))

	if len(got) != 2 {
		t.Fatalf("the feed holds %d notes, 2 are expected", len(got))
	}
}

// TestTheRulesOfTheFeedHoldToTheWholeOfTheFeed checks that the pages of the
// feed follow one another without a gap.
//
// The rules of the feed are held to the whole of the notes the view reads and
// not to a page of them, so that the pages of the feed walk over the same
// list. A rule that depends on the page would let an account take a page of
// the feed over and over again, because the notes it left out of a page would
// be read again in the page that follows it.
func TestTheRulesOfTheFeedHoldToTheWholeOfTheFeed(t *testing.T) {
	items := []item{
		{id: "9", userID: "alice", text: "one"},
		{id: "8", userID: "alice", text: "two"},
		{id: "7", userID: "alice", text: "three"},
		{id: "6", userID: "bob", text: "four"},
		{id: "5", userID: "bob", text: "five"},
		{id: "4", userID: "carol", text: "six"},
	}

	kept := diversify(items, 0)

	// The feed holds the two newest notes of alice, the two notes of bob and
	// the note of carol.
	if len(kept) != 5 {
		t.Fatalf("the feed holds %d notes, 5 are expected", len(kept))
	}
	if kept[2].userID != "bob" {
		t.Fatalf("the feed holds the note of %q third, the note of bob is expected", kept[2].userID)
	}

	// The pages of the feed walk with the oldest note of the page before them,
	// and every note of the feed is read once.
	seen := map[string]bool{}
	for offset := 0; offset < len(kept); offset += 2 {
		page := pageOf(kept, offset, 2)
		if len(page) == 0 {
			break
		}
		for _, it := range page {
			if seen[it.id] {
				t.Fatalf("the note %q is in two pages of the feed", it.id)
			}
			seen[it.id] = true
		}
	}

	if len(seen) != len(kept) {
		t.Fatalf("the pages of the feed hold %d notes, the feed holds %d", len(seen), len(kept))
	}
}

// TestThePageOfTheFeedIsTakenAfterTheRules checks that the page of the feed
// is a part of the list the rules held and not a part of the list before them.
//
// The rules are held to the whole of the notes the view reads, and the page is
// taken out of them afterwards, so that the page holds as many notes as the
// caller asked for.
func TestThePageOfTheFeedIsTakenAfterTheRules(t *testing.T) {
	items := []item{
		{id: "3", userID: "alice", text: "one"},
		{id: "2", userID: "alice", text: "two"},
		{id: "1", userID: "alice", text: "three"},
	}

	kept := diversify(items, 0)
	if len(kept) != maxNotesPerAuthor {
		t.Fatalf("the feed holds %d notes, %d are expected", len(kept), maxNotesPerAuthor)
	}

	page := pageOf(kept, 0, 10)
	if len(page) != maxNotesPerAuthor {
		t.Fatalf("the page holds %d notes, %d are expected", len(page), maxNotesPerAuthor)
	}
}

func TestTheSliceOfTheInstanceIsWrittenAsNothingWhenItHoldsBoth(t *testing.T) {
	if origin := originParam(OriginCombined); origin != nil {
		t.Fatalf("the slice that holds both is written as %q, it is written as nothing", *origin)
	}
	if origin := originParam(OriginLocal); origin == nil || *origin != "local" {
		t.Fatal("the slice of this instance is not written as the local one")
	}
	if origin := originParam(OriginRemote); origin == nil || *origin != "remote" {
		t.Fatal("the slice of the other instances is not written as the remote one")
	}
}
