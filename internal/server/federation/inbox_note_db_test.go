//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	_ "embed"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/hashtag"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/systemaccount"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
)

//go:embed testdata/sql/inbox_note_db_test/anAccount-01.sql
var sqlFixtureinboxnotedbtestanAccount01 string

//go:embed testdata/sql/inbox_note_db_test/TestTheRemoteNoteUpdatesItsAuthor-01.sql
var sqlFixtureinboxnotedbtestTestTheRemoteNoteUpdatesItsAuthor01 string

//go:embed testdata/sql/inbox_note_db_test/TestTheRemoteNoteUpdatesItsAuthor-02.sql
var sqlFixtureinboxnotedbtestTestTheRemoteNoteUpdatesItsAuthor02 string

//go:embed testdata/sql/inbox_note_db_test/TestTheStaleChangeOfANoteOfAnotherInstanceIsLeftAlone-01.sql
var sqlFixtureinboxnotedbtestTestTheStaleChangeOfANoteOfAnotherInstanceIsLeftAlone01 string

//go:embed testdata/sql/inbox_note_db_test/TestTheStaleChangeOfANoteOfAnotherInstanceIsLeftAlone-02.sql
var sqlFixtureinboxnotedbtestTestTheStaleChangeOfANoteOfAnotherInstanceIsLeftAlone02 string

//go:embed testdata/sql/inbox_note_db_test/TestTheInstanceCountsTheNotesOfAnotherInstance-01.sql
var sqlFixtureinboxnotedbtestTestTheInstanceCountsTheNotesOfAnotherInstance01 string

//go:embed testdata/sql/inbox_note_db_test/TestTheInstanceCountsTheNotesOfAnotherInstance-02.sql
var sqlFixtureinboxnotedbtestTestTheInstanceCountsTheNotesOfAnotherInstance02 string

//go:embed testdata/sql/inbox_note_db_test/TestTheInstanceCountsTheNotesOfAnotherInstance-03.sql
var sqlFixtureinboxnotedbtestTestTheInstanceCountsTheNotesOfAnotherInstance03 string

//go:embed testdata/sql/inbox_note_db_test/TestTheInstanceCountsTheNotesOfAnotherInstance-04.sql
var sqlFixtureinboxnotedbtestTestTheInstanceCountsTheNotesOfAnotherInstance04 string

//go:embed testdata/sql/inbox_note_db_test/TestTheInstanceCountsTheNotesOfAnotherInstance-05.sql
var sqlFixtureinboxnotedbtestTestTheInstanceCountsTheNotesOfAnotherInstance05 string

//go:embed testdata/sql/inbox_note_db_test/TestTheInstanceCountsTheNotesOfAnotherInstance-06.sql
var sqlFixtureinboxnotedbtestTestTheInstanceCountsTheNotesOfAnotherInstance06 string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// anAccount writes an account down and answers with it.
//
// The host of the account is empty for an account of the instance and names
// the other instance for an account of another one.
func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, name, host string) *sqlc.User {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixtureinboxnotedbtestanAccount01,
		id, name, nullable(host), nullable("https://"+host+"/users/"+name)); err != nil {
		t.Fatalf("write the account %s: %v", name, err)
	}

	account, err := user.NewService(pool, sqlc.New(pool), &config.Config{}).FindByID(ctx, id)
	if err != nil {
		t.Fatalf("read the account %s: %v", name, err)
	}
	return account
}

// nullable turns an empty text into nothing, so that the account of the
// instance holds the empty columns of a local account.
func nullable(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// An inbound note still updates its author's count after antenna removal.
func TestTheRemoteNoteUpdatesItsAuthor(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	cfg := &config.Config{URL: "http://127.0.0.1:3000", Host: "127.0.0.1"}
	bob := anAccount(t, ctx, pool, "bob", "remote.example")
	noteID := mid.AID(time.Now())
	uri := "https://remote.example/notes/1"
	if _, err := pool.Exec(ctx, sqlFixtureinboxnotedbtestTestTheRemoteNoteUpdatesItsAuthor01, noteID, bob.ID, uri, "remote.example"); err != nil {
		t.Fatal(err)
	}
	service := New(Options{Pool: func() *db.Pool { return pool }, Config: cfg})
	service.SetDeps(&api.Deps{Pool: pool, Config: cfg, Users: user.NewService(pool, sqlc.New(pool), cfg), Hashtags: hashtag.NewService(pool, sqlc.New(pool), cfg), SystemAccounts: systemaccount.NewService(pool, sqlc.New(pool), cfg)})
	service.inboxActions().collectTheNote(ctx, &activitypub.RemoteNote{ID: noteID, UserID: bob.ID, URI: uri}, &activitypub.RemoteAccount{ID: bob.ID, Username: bob.Username, Host: "remote.example", URI: *bob.URI})
	var count int
	if err := pool.QueryRow(ctx, sqlFixtureinboxnotedbtestTestTheRemoteNoteUpdatesItsAuthor02, bob.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("remote note count %d, error %v", count, err)
	}
}

// TestTheStaleChangeOfANoteOfAnotherInstanceIsLeftAlone checks that a change
// of a note of another instance that the instance heard of already leaves the
// note alone.
//
// The other instance sends the activity of a change again when it does not
// hear the answer, and the changes of a note that was changed twice may
// arrive out of their order. A change that is not newer than the one the row
// of the note holds already must not take the newer change back, as the
// reader of Mastodon holds the change that it heard of already.
func TestTheStaleChangeOfANoteOfAnotherInstanceIsLeftAlone(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	cfg := &config.Config{URL: "http://miuno.example", Host: "miuno.example"}

	bob := anAccount(t, ctx, pool, "bob", "remote.example")

	noteID := mid.AID(time.Now())
	remoteURI := "https://remote.example/notes/" + noteID
	editedAt := time.Now().UTC().Add(-30 * time.Minute).Truncate(time.Millisecond)
	if _, err := pool.Exec(ctx, sqlFixtureinboxnotedbtestTestTheStaleChangeOfANoteOfAnotherInstanceIsLeftAlone01,
		noteID, bob.ID, "current", remoteURI, "remote.example", editedAt); err != nil {
		t.Fatalf("write the note of the other instance: %v", err)
	}

	actions := &inboxActions{
		notes: note.NewService(pool, sqlc.New(pool), cfg),
		cfg:   cfg,
		pool:  pool,
	}
	actor := &activitypub.RemoteAccount{ID: bob.ID, Username: bob.Username, Host: "remote.example", URI: *bob.URI}

	changeOf := func(moment time.Time, content string) map[string]any {
		return map[string]any{
			"id":      remoteURI,
			"type":    "Note",
			"content": content,
			"updated": moment.Format(time.RFC3339),
		}
	}
	textOf := func() string {
		var text *string
		if err := pool.QueryRow(ctx, sqlFixtureinboxnotedbtestTestTheStaleChangeOfANoteOfAnotherInstanceIsLeftAlone02, noteID).Scan(&text); err != nil {
			t.Fatalf("read the note: %v", err)
		}
		if text == nil {
			return ""
		}
		return *text
	}

	// The change the instance heard of already is answered with the name of
	// the skip, and the note holds the change it holds.
	answer, err := actions.updateNote(ctx, actor, changeOf(editedAt, "repeated"))
	if err != nil || answer != "skip: edit already applied" {
		t.Fatalf("the change that was heard of again was answered with %q, %v", answer, err)
	}
	if text := textOf(); text != "current" {
		t.Fatalf("the repeated change wrote the text %q, want current", text)
	}

	// A change that is older than the one the row holds is left alone as
	// well.
	answer, err = actions.updateNote(ctx, actor, changeOf(editedAt.Add(-10*time.Minute), "stale"))
	if err != nil || answer != "skip: edit already applied" {
		t.Fatalf("the stale change was answered with %q, %v", answer, err)
	}
	if text := textOf(); text != "current" {
		t.Fatalf("the stale change wrote the text %q, want current", text)
	}

	// A change that is newer is written down.
	answer, err = actions.updateNote(ctx, actor, changeOf(time.Now().UTC(), "newer"))
	if err != nil || answer != "ok: Note updated" {
		t.Fatalf("the newer change was answered with %q, %v", answer, err)
	}
	if text := textOf(); text != "newer" {
		t.Fatalf("the newer change wrote the text %q, want newer", text)
	}
}

// TestTheInstanceCountsTheNotesOfAnotherInstance checks that a note of
// another instance counts towards the notes of the instance it came from and
// towards the chart of it, and that the taking of the note away follows both
// of them back.
//
// The upstream backend tells the service of the instances of the federation
// with the queue that folds the counts when a note of another instance is
// written, and its chart of the instances of the federation beside it.
//
// Source: packages/backend/src/core/NoteCreateService.ts:765,
// packages/backend/src/core/NoteDeleteService.ts:104
func TestTheInstanceCountsTheNotesOfAnotherInstance(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	cfg := &config.Config{URL: "http://miuno.example", Host: "miuno.example"}

	bob := anAccount(t, ctx, pool, "bob", "remote.example")

	// The row of the instance the note came from, which the register of its
	// accounts put into the database.
	if _, err := pool.Exec(ctx, sqlFixtureinboxnotedbtestTestTheInstanceCountsTheNotesOfAnotherInstance01, mid.AID(time.Now())); err != nil {
		t.Fatalf("write the instance: %v", err)
	}

	// A note of another instance that the instance holds.
	noteID := mid.AID(time.Now())
	remoteURI := "https://remote.example/notes/" + noteID
	if _, err := pool.Exec(ctx, sqlFixtureinboxnotedbtestTestTheInstanceCountsTheNotesOfAnotherInstance02,
		noteID, bob.ID, "hello", remoteURI, "remote.example"); err != nil {
		t.Fatalf("write the note: %v", err)
	}

	actions := &inboxActions{
		accounts: user.NewService(pool, sqlc.New(pool), cfg),
		notes:    note.NewService(pool, sqlc.New(pool), cfg),
		cfg:      cfg,
		pool:     pool,
	}
	actor := &activitypub.RemoteAccount{ID: bob.ID, Username: bob.Username, Host: "remote.example", URI: *bob.URI}

	// The note is counted into the instance and into the chart of it.
	actions.collectTheNote(ctx, &activitypub.RemoteNote{ID: noteID, UserID: bob.ID, URI: remoteURI}, actor)

	var notesCount int
	if err := pool.QueryRow(ctx, sqlFixtureinboxnotedbtestTestTheInstanceCountsTheNotesOfAnotherInstance03, "remote.example").Scan(&notesCount); err != nil {
		t.Fatalf("read the notes of the instance: %v", err)
	}
	if notesCount != 1 {
		t.Fatalf("the instance holds %d notes of remote.example, want 1", notesCount)
	}
	var total, inc int
	if err := pool.QueryRow(ctx, sqlFixtureinboxnotedbtestTestTheInstanceCountsTheNotesOfAnotherInstance04).Scan(&total, &inc); err != nil {
		t.Fatalf("read the chart of the instance: %v", err)
	}
	if total != 1 || inc != 1 {
		t.Fatalf("the chart of the instance holds %d total, %d inc, want 1, 1", total, inc)
	}

	// The note is taken away, and the instance and the chart of it follow it
	// out.
	target, err := sqlc.New(pool).NoteOfID(ctx, noteID)
	if err != nil {
		t.Fatalf("read the note for the taking away: %v", err)
	}
	if err := actions.notes.Delete(ctx, &target, false); err != nil {
		t.Fatalf("take the note away: %v", err)
	}

	if err := pool.QueryRow(ctx, sqlFixtureinboxnotedbtestTestTheInstanceCountsTheNotesOfAnotherInstance05, "remote.example").Scan(&notesCount); err != nil {
		t.Fatalf("read the notes of the instance: %v", err)
	}
	if notesCount != 0 {
		t.Fatalf("the instance holds %d notes of remote.example after the taking away, want 0", notesCount)
	}
	if err := pool.QueryRow(ctx, sqlFixtureinboxnotedbtestTestTheInstanceCountsTheNotesOfAnotherInstance06).Scan(&total, &inc); err != nil {
		t.Fatalf("read the chart of the instance: %v", err)
	}
	if total != 0 || inc != 1 {
		t.Fatalf("the chart of the instance holds %d total, %d dec, want 0, 1", total, inc)
	}
}
