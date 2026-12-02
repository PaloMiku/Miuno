//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package clip_test

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/clip"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/stream"
)

//go:embed testdata/sql/dbtest_test/anAccount-01.sql
var sqlFixturedbtesttestanAccount01 string

//go:embed testdata/sql/dbtest_test/aNote-01.sql
var sqlFixturedbtesttestaNote01 string

//go:embed testdata/sql/dbtest_test/theClippedCountOfANote.sql
var sqlFixturedbtesttesttheClippedCountOfANote string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// aService returns the service of the clips of the instance.
//
// The clip service reads no policy: the limit of the clips of an account and
// the limit of the notes of a clip are handed in by the endpoint, because a
// service that read them would need the role domain and the role domain reads
// the accounts.
func aService(pool *db.Pool) *clip.Service {
	return clip.NewService(pool, sqlc.New(pool), &config.Config{})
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

// aNote writes a note down and answers with its identifier.
func aNote(t *testing.T, ctx context.Context, pool *db.Pool, author *sqlc.User, text string) string {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestaNote01, id, author.ID, text); err != nil {
		t.Fatalf("write the note %q: %v", text, err)
	}
	return id
}

// aClip makes a clip and answers with it.
func aClip(t *testing.T, ctx context.Context, service *clip.Service, owner *sqlc.User, name string, isPublic bool) *sqlc.Clip {
	t.Helper()

	created, err := service.Create(ctx, owner, name, isPublic, nil, 10)
	if err != nil {
		t.Fatalf("make the clip %q: %v", name, err)
	}
	return created
}

// theClippedCount reads the number of the clips that hold a note.
func theClippedCount(t *testing.T, ctx context.Context, pool *db.Pool, noteID string) int16 {
	t.Helper()

	var count int16
	if err := pool.QueryRow(ctx, sqlFixturedbtesttesttheClippedCountOfANote, noteID).Scan(&count); err != nil {
		t.Fatalf("read the clipped count of the note: %v", err)
	}
	return count
}

// TestAClipHoldsTheNotesOfItsOwner checks the notes a clip collects.
//
// The number of the notes of a clip is read from the memberships, and the
// number the note answers is kept beside them: a note that enters a clip is
// counted once on both sides, and a note that leaves is uncounted on both
// sides and never below zero.
func TestAClipHoldsTheNotesOfItsOwner(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	found := aClip(t, ctx, service, alice, "reading", false)

	first := aNote(t, ctx, pool, alice, "the first note")
	second := aNote(t, ctx, pool, alice, "the second note")

	for _, noteID := range []string{first, second} {
		if err := service.AddNote(ctx, alice, found.ID, noteID, 200); err != nil {
			t.Fatalf("add the note to the clip: %v", err)
		}
	}

	count, err := service.NoteCount(ctx, found.ID)
	if err != nil {
		t.Fatalf("count the notes of the clip: %v", err)
	}
	if count != 2 {
		t.Fatalf("the clip holds two notes, the count answered with %d", count)
	}

	if got := theClippedCount(t, ctx, pool, first); got != 1 {
		t.Fatalf("the note is held by one clip, the note answered with %d", got)
	}

	// The moment a note was last added to a clip is the moment the clip was
	// used, which is what the list of the clips is ordered by.
	used, err := service.Find(ctx, found.ID)
	if err != nil {
		t.Fatalf("read the clip: %v", err)
	}
	if !sqlc.HasMoment(used.LastClippedAt) {
		t.Fatal("the clip that took a note names no moment it was used at")
	}

	if err := service.RemoveNote(ctx, alice.ID, found.ID, first); err != nil {
		t.Fatalf("take the note out of the clip: %v", err)
	}
	if got := theClippedCount(t, ctx, pool, first); got != 0 {
		t.Fatalf("the note left its only clip, the note answered with %d", got)
	}

	// A note that is not in the clip is not taken out of it twice, and the
	// count of the note does not go below zero on the second try.
	if err := service.RemoveNote(ctx, alice.ID, found.ID, first); !errors.Is(err, clip.ErrNoSuchNote) {
		t.Fatalf("taking the note out twice answered with %v", err)
	}
	if got := theClippedCount(t, ctx, pool, first); got != 0 {
		t.Fatalf("the note answered with %d clips after it was taken out twice", got)
	}
}

// TestAClipStopsAtTheLimitOfItsOwner checks the two limits of the clips.
//
// The limit of the clips of an account and the limit of the notes of a clip
// are the policies clipLimit and noteEachClipsLimit, which the endpoint reads
// and hands in. A limit of n lets n of the thing be made and refuses the one
// after it.
func TestAClipStopsAtTheLimitOfItsOwner(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")

	const clipLimit = 2
	for i := 0; i < clipLimit; i++ {
		if _, err := service.Create(ctx, alice, "clip", false, nil, clipLimit); err != nil {
			t.Fatalf("make the clip %d of %d: %v", i+1, clipLimit, err)
		}
	}
	if _, err := service.Create(ctx, alice, "one too many", false, nil, clipLimit); !errors.Is(err, clip.ErrTooManyClips) {
		t.Fatalf("the account made one clip more than the limit, and the answer was %v", err)
	}

	found := aClip(t, ctx, service, alice, "notes", false)

	const noteLimit = 2
	for i := 0; i < noteLimit; i++ {
		noteID := aNote(t, ctx, pool, alice, "note of the clip")
		if err := service.AddNote(ctx, alice, found.ID, noteID, noteLimit); err != nil {
			t.Fatalf("add the note %d of %d to the clip: %v", i+1, noteLimit, err)
		}
	}

	oneTooMany := aNote(t, ctx, pool, alice, "one note too many")
	if err := service.AddNote(ctx, alice, found.ID, oneTooMany, noteLimit); !errors.Is(err, clip.ErrTooManyClipNotes) {
		t.Fatalf("the clip took one note more than the limit, and the answer was %v", err)
	}
	if got := theClippedCount(t, ctx, pool, oneTooMany); got != 0 {
		t.Fatalf("the note the clip refused answers with %d clips", got)
	}
}

// TestANoteIsClippedOnce checks that a clip holds a note once.
//
// The unique index of the pair of a note and a clip is what holds the rule,
// and the service turns the refusal of the index into a rule of its own rather
// than into an error of the database.
func TestANoteIsClippedOnce(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	found := aClip(t, ctx, service, alice, "once", false)
	noteID := aNote(t, ctx, pool, alice, "a note")

	if err := service.AddNote(ctx, alice, found.ID, noteID, 200); err != nil {
		t.Fatalf("add the note to the clip: %v", err)
	}
	if err := service.AddNote(ctx, alice, found.ID, noteID, 200); !errors.Is(err, clip.ErrAlreadyClipped) {
		t.Fatalf("the clip took the same note twice, and the answer was %v", err)
	}

	// The second try changed nothing, so the note is counted once.
	if got := theClippedCount(t, ctx, pool, noteID); got != 1 {
		t.Fatalf("the note is held by one clip, the note answered with %d", got)
	}

	// The account of the clip alone adds to it, so a note of the limit or of
	// the rule of another account is not what the second try failed on.
	if err := service.AddNote(ctx, alice, found.ID, "no-such-note", 200); !errors.Is(err, clip.ErrNoSuchNote) {
		t.Fatalf("adding a note that is not there answered with %v", err)
	}
}

// TestAPrivateClipIsReadByItsOwnerAlone checks who may read a clip.
//
// A clip that is not public is answered to its owner alone, and to nobody at
// all when the caller is not signed in; a public clip is answered to anyone.
// The endpoint reports both refusals as a clip that is not there, so that the
// answer says nothing about what another account holds.
func TestAPrivateClipIsReadByItsOwnerAlone(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	private := aClip(t, ctx, service, alice, "private", false)
	public := aClip(t, ctx, service, alice, "public", true)

	if _, err := service.Read(ctx, private.ID, alice); err != nil {
		t.Fatalf("the owner read the clip she made: %v", err)
	}
	if _, err := service.Read(ctx, private.ID, bob); !errors.Is(err, clip.ErrNoSuchClip) {
		t.Fatalf("another account read a clip that is not public, and the answer was %v", err)
	}
	if _, err := service.Read(ctx, private.ID, nil); !errors.Is(err, clip.ErrNoSuchClip) {
		t.Fatalf("a caller that is not signed in read a clip that is not public, and the answer was %v", err)
	}

	if _, err := service.Read(ctx, public.ID, bob); err != nil {
		t.Fatalf("another account read a clip that is public: %v", err)
	}
	if _, err := service.Read(ctx, public.ID, nil); err != nil {
		t.Fatalf("a caller that is not signed in read a clip that is public: %v", err)
	}

	// The list of the clips of an account answers the public ones alone to a
	// caller who is not the owner.
	listed, err := service.OfOwner(ctx, alice.ID, true, clip.ListOptions{Limit: 10})
	if err != nil {
		t.Fatalf("list the public clips of the account: %v", err)
	}
	if len(listed) != 1 {
		t.Fatalf("the account holds one public clip, the list answered with %d", len(listed))
	}
	if listed[0].ID != public.ID {
		t.Fatal("the list of the public clips answered with a clip that is not public")
	}
}

// TestDeletingAClipTakesItsNotesAndMarksAway checks what a deleted clip takes.
//
// The clip goes, the memberships of it and the marks of the accounts that
// favorited it go with it, because the foreign keys cascade, and the notes
// stay: a clip collects notes another account wrote, and taking the clip away
// is not taking the notes away.
func TestDeletingAClipTakesItsNotesAndMarksAway(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	found := aClip(t, ctx, service, alice, "going away", true)
	kept := aClip(t, ctx, service, alice, "staying", true)

	noteID := aNote(t, ctx, pool, alice, "a note of two clips")
	for _, clipID := range []string{found.ID, kept.ID} {
		if err := service.AddNote(ctx, alice, clipID, noteID, 200); err != nil {
			t.Fatalf("add the note to the clip: %v", err)
		}
	}

	if err := service.Favorite(ctx, bob.ID, found.ID); err != nil {
		t.Fatalf("mark the clip: %v", err)
	}

	if err := service.Delete(ctx, alice.ID, found.ID); err != nil {
		t.Fatalf("delete the clip: %v", err)
	}

	if _, err := service.Read(ctx, found.ID, alice); !errors.Is(err, clip.ErrNoSuchClip) {
		t.Fatalf("the clip stayed after it was deleted, and the answer was %v", err)
	}

	count, err := service.NoteCount(ctx, found.ID)
	if err != nil {
		t.Fatalf("count the notes of the deleted clip: %v", err)
	}
	if count != 0 {
		t.Fatalf("the deleted clip still holds %d notes", count)
	}

	marks, err := service.FavoriteCount(ctx, found.ID)
	if err != nil {
		t.Fatalf("count the marks of the deleted clip: %v", err)
	}
	if marks != 0 {
		t.Fatalf("the deleted clip is still marked %d times", marks)
	}

	// The note is held by the clip that stayed, and the clip that stayed
	// holds the note.
	stillThere, err := service.Find(ctx, kept.ID)
	if err != nil {
		t.Fatalf("read the clip that stayed: %v", err)
	}
	if stillThere.ID != kept.ID {
		t.Fatal("the clip that stayed is not the clip that was read")
	}

	count, err = service.NoteCount(ctx, kept.ID)
	if err != nil {
		t.Fatalf("count the notes of the clip that stayed: %v", err)
	}
	if count != 1 {
		t.Fatalf("the clip that stayed holds one note, the count answered with %d", count)
	}

	// The note itself is not deleted with the clip, which is why the count of
	// the clips that hold it is the count of the one clip that stayed.
	if got := theClippedCount(t, ctx, pool, noteID); got != 2 {
		t.Fatalf("the note was held by two clips, the note answered with %d", got)
	}
}

// theChangeOfTheClip reads the next change of the given clip from the stream,
// and reports whether one arrived before the deadline.
//
// The changes of the other clips are passed over: the stream is the stream of
// the instance, and a test listens to it beside whatever else publishes to it.
func theChangeOfTheClip(subscriber *stream.Subscriber, clipID string, wait time.Duration) (string, bool) {
	deadline := time.NewTimer(wait)
	defer deadline.Stop()

	for {
		select {
		case event, ok := <-subscriber.Events():
			if !ok {
				return "", false
			}
			if event.Type != string(stream.DeliveryClip) {
				continue
			}
			change, ok := event.Body.(stream.ClipStreamEvent)
			if !ok || change.ClipID != clipID {
				continue
			}
			return change.Type, true
		case <-deadline.C:
			return "", false
		}
	}
}

// TestAChangeOfAClipIsToldToTheStream checks what the service announces.
//
// A clip that takes a note and a clip that is deleted are told on the stream of
// the clips, which is what the connections of the clients that watch the clip
// listen to: the note of a clip is a change of the clip rather than a note of a
// timeline, and a client that watches the clip reloads it when it hears of one.
func TestAChangeOfAClipIsToldToTheStream(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	events := stream.Default.Subscribe()
	t.Cleanup(events.Close)

	alice := anAccount(t, ctx, pool, "alice")
	found := aClip(t, ctx, service, alice, "watched", false)
	noteID := aNote(t, ctx, pool, alice, "a note of the clip")

	if err := service.AddNote(ctx, alice, found.ID, noteID, 200); err != nil {
		t.Fatalf("add the note to the clip: %v", err)
	}
	if kind, ok := theChangeOfTheClip(events, found.ID, 5*time.Second); !ok || kind != stream.EventClipUpdated {
		t.Fatalf("the clip that took a note answered with %q, want %q", kind, stream.EventClipUpdated)
	}

	name := "renamed"
	if err := service.Update(ctx, alice.ID, found.ID, &name, nil, nil); err != nil {
		t.Fatalf("rename the clip: %v", err)
	}

	if err := service.Delete(ctx, alice.ID, found.ID); err != nil {
		t.Fatalf("delete the clip: %v", err)
	}
	if kind, ok := theChangeOfTheClip(events, found.ID, 5*time.Second); !ok || kind != stream.EventClipDeleted {
		t.Fatalf("the deleted clip answered with %q, want %q", kind, stream.EventClipDeleted)
	}
}

// TestTheClipsOfAnAccountStopAtItsOwner checks whose clips a list answers.
//
// The list of the clips of an account is the list of the clips that account
// made, and a clip another account made is not in it even when it is public.
func TestTheClipsOfAnAccountStopAtItsOwner(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	mine := aClip(t, ctx, service, alice, "mine", false)
	aClip(t, ctx, service, bob, "the clip of another account", false)

	clips, err := service.OfOwner(ctx, alice.ID, false, clip.ListOptions{Limit: 10})
	if err != nil {
		t.Fatalf("list the clips of the account: %v", err)
	}
	if len(clips) != 1 {
		t.Fatalf("the account made one clip, the list answered with %d", len(clips))
	}
	if clips[0].ID != mine.ID {
		t.Fatal("the list answered with a clip another account made")
	}

	// The other account may not change the clip of the owner, and the clip is
	// not changed by the try.
	name := "stolen"
	if err := service.Update(ctx, bob.ID, mine.ID, &name, nil, nil); !errors.Is(err, clip.ErrNoSuchClip) {
		t.Fatalf("another account changed the clip of the owner, and the answer was %v", err)
	}
	if err := service.Delete(ctx, bob.ID, mine.ID); !errors.Is(err, clip.ErrNoSuchClip) {
		t.Fatalf("another account deleted the clip of the owner, and the answer was %v", err)
	}

	unchanged, err := service.Find(ctx, mine.ID)
	if err != nil {
		t.Fatalf("read the clip of the owner: %v", err)
	}
	if unchanged.Name != "mine" {
		t.Fatalf("the clip of the owner is named %q", unchanged.Name)
	}
}
