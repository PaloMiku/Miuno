//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	_ "embed"
	"strings"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/inbox_announce_db_test/TestTheAnnounceOfAHostTheInstanceBlockedIsLeftAlone-01.sql
var sqlFixtureinboxannouncedbtestTestTheAnnounceOfAHostTheInstanceBlockedIsLeftAlone01 string

//go:embed testdata/sql/inbox_announce_db_test/TestTheAnnounceOfAHostTheInstanceBlockedIsLeftAlone-02.sql
var sqlFixtureinboxannouncedbtestTestTheAnnounceOfAHostTheInstanceBlockedIsLeftAlone02 string

//go:embed testdata/sql/inbox_announce_db_test/TestTheAnnounceOfAHostTheInstanceBlockedIsLeftAlone-03.sql
var sqlFixtureinboxannouncedbtestTestTheAnnounceOfAHostTheInstanceBlockedIsLeftAlone03 string

//go:embed testdata/sql/inbox_announce_db_test/TestTheAnnounceOfAHostTheInstanceBlockedIsLeftAlone-04.sql
var sqlFixtureinboxannouncedbtestTestTheAnnounceOfAHostTheInstanceBlockedIsLeftAlone04 string

//go:embed testdata/sql/inbox_announce_db_test/sharingsOf-01.sql
var sqlFixtureinboxannouncedbtestsharingsOf01 string

//go:embed testdata/sql/inbox_announce_db_test/TestTheAnnounceCarriesTheMomentTheActivitySaysItWasCarriedOut-01.sql
var sqlFixtureinboxannouncedbtestTestTheAnnounceCarriesTheMomentTheActivitySaysItWasCarriedOut01 string

//go:embed testdata/sql/inbox_announce_db_test/TestTheAnnounceCarriesTheMomentTheActivitySaysItWasCarriedOut-02.sql
var sqlFixtureinboxannouncedbtestTestTheAnnounceCarriesTheMomentTheActivitySaysItWasCarriedOut02 string

//go:embed testdata/sql/inbox_announce_db_test/TestTheAnnounceCarriesTheMomentTheActivitySaysItWasCarriedOut-03.sql
var sqlFixtureinboxannouncedbtestTestTheAnnounceCarriesTheMomentTheActivitySaysItWasCarriedOut03 string

// TestTheAnnounceOfAHostTheInstanceBlockedIsLeftAlone checks that the sharing
// of a note that another instance wrote is held against the settings of the
// instance before the note is read.
//
// A relay carries the notes of every instance that follows it, so the note
// that a relay shares may live on an instance the instance blocked, and the
// instance that holds no queue answers the activities it receives in place,
// where the check of the queue processor does not run either.
func TestTheAnnounceOfAHostTheInstanceBlockedIsLeftAlone(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	cfg := &config.Config{URL: "http://miuno.example", Host: "miuno.example"}

	// The settings of the instance name the instance of the sender as one
	// the instance federates with not at all. The settings the process holds
	// from a read of an earlier test are taken away, for the row the test
	// wrote has to be the row the sharing is held against, and they are put
	// back the way they were at the end.
	if _, err := pool.Exec(ctx, sqlFixtureinboxannouncedbtestTestTheAnnounceOfAHostTheInstanceBlockedIsLeftAlone01); err != nil {
		t.Fatalf("write the settings of the instance: %v", err)
	}
	meta.Forget()
	defer func() {
		if _, err := pool.Exec(ctx, sqlFixtureinboxannouncedbtestTestTheAnnounceOfAHostTheInstanceBlockedIsLeftAlone02); err != nil {
			t.Errorf("put the settings of the instance back: %v", err)
		}
		meta.Forget()
	}()

	alice := anAccount(t, ctx, pool, "alice", "")
	bob := anAccount(t, ctx, pool, "bob", "blocked.example")

	// The note of the instance that the sharing points at, under the
	// address the instance answers for it with.
	noteID := mid.AID(time.Now())
	localURI := cfg.URL + "/notes/" + noteID
	if _, err := pool.Exec(ctx, sqlFixtureinboxannouncedbtestTestTheAnnounceOfAHostTheInstanceBlockedIsLeftAlone03, noteID, alice.ID); err != nil {
		t.Fatalf("write the note of the instance: %v", err)
	}

	// The actions hold the service of the notes for the check at the entry
	// alone: the sharing of an instance that is blocked is left alone before
	// the note it points at is read, so no other service is asked.
	actions := &inboxActions{notes: &note.Service{}, cfg: cfg, pool: pool}

	answer, err := actions.Announce(ctx,
		&activitypub.RemoteAccount{ID: bob.ID, Username: bob.Username, Host: "blocked.example", URI: *bob.URI},
		map[string]any{"id": "https://blocked.example/activities/1"},
		map[string]any{"id": localURI},
		nil,
	)
	if err != nil {
		t.Fatalf("carry the sharing out: %v", err)
	}
	if !strings.HasPrefix(answer, "skip") {
		t.Fatalf("the sharing of an instance that is blocked was answered with %q, want one that says it was left alone", answer)
	}

	shares := 0
	if err := pool.QueryRow(ctx, sqlFixtureinboxannouncedbtestTestTheAnnounceOfAHostTheInstanceBlockedIsLeftAlone04, noteID).Scan(&shares); err != nil {
		t.Fatalf("read the sharings of the note: %v", err)
	}
	if shares != 0 {
		t.Fatalf("the note was shared %d times, want none", shares)
	}
}

// sharingsOf returns the identifiers of the sharings of a note, in the order
// of the moments they were carried out at.
func sharingsOf(t *testing.T, ctx context.Context, pool *db.Pool, noteID string) []string {
	t.Helper()

	rows, err := pool.Query(ctx, sqlFixtureinboxannouncedbtestsharingsOf01, noteID)
	if err != nil {
		t.Fatalf("read the sharings of the note: %v", err)
	}
	defer rows.Close()

	identifiers := []string{}
	for rows.Next() {
		var identifier string
		if err := rows.Scan(&identifier); err != nil {
			t.Fatalf("read a sharing of the note: %v", err)
		}
		identifiers = append(identifiers, identifier)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the sharings of the note: %v", err)
	}
	return identifiers
}

// TestTheAnnounceCarriesTheMomentTheActivitySaysItWasCarriedOut checks that
// the row of a sharing holds the moment the activity that carried it names,
// and that a sharing whose moment lies before the moment the note it shares
// was written is left alone.
//
// The upstream backend reads the moment out of the field `published` of the
// activity, and the row of the sharing holds it: the account that shared the
// note shared it when its instance says it did, not when the activity
// arrived. An activity that says it went out before the note it shares
// existed was malformed, and the upstream backend leaves it alone.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts (announceNote)
func TestTheAnnounceCarriesTheMomentTheActivitySaysItWasCarriedOut(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	cfg := &config.Config{URL: "http://miuno.example", Host: "miuno.example"}

	// The instance federates with the instance of the account that shares
	// the note, and the settings another test holds in the cache of the
	// process are taken away. The settings are put back the way they were at
	// the end.
	if _, err := pool.Exec(ctx, sqlFixtureinboxannouncedbtestTestTheAnnounceCarriesTheMomentTheActivitySaysItWasCarriedOut01); err != nil {
		t.Fatalf("write the settings of the instance: %v", err)
	}
	meta.Forget()
	defer func() {
		if _, err := pool.Exec(ctx, sqlFixtureinboxannouncedbtestTestTheAnnounceCarriesTheMomentTheActivitySaysItWasCarriedOut02); err != nil {
			t.Errorf("put the settings of the instance back: %v", err)
		}
		meta.Forget()
	}()

	alice := anAccount(t, ctx, pool, "alice", "")
	bob := anAccount(t, ctx, pool, "bob", "remote.example")

	// The note of the instance that the sharings point at. The note was
	// written a while ago, so the sharings of it carry moments that lie
	// between the moment it was written at and the moment they arrive.
	noteID := mid.AID(time.Now().Add(-2 * time.Hour))
	localURI := cfg.URL + "/notes/" + noteID
	if _, err := pool.Exec(ctx, sqlFixtureinboxannouncedbtestTestTheAnnounceCarriesTheMomentTheActivitySaysItWasCarriedOut03, noteID, alice.ID); err != nil {
		t.Fatalf("write the note of the instance: %v", err)
	}
	writtenAt, err := mid.ParseAID(noteID)
	if err != nil {
		t.Fatalf("read the moment the note was written: %v", err)
	}

	actions := &inboxActions{
		accounts:    user.NewService(pool, sqlc.New(pool), cfg),
		notes:       note.NewService(pool, sqlc.New(pool), cfg),
		instanceURL: cfg.URL,
		cfg:         cfg,
		pool:        pool,
	}
	actor := &activitypub.RemoteAccount{ID: bob.ID, Username: bob.Username, Host: "remote.example", URI: *bob.URI}

	// A sharing whose moment lies after the note was written is written with
	// that moment.
	sharedAt := time.Now().Add(-time.Hour)
	answer, err := actions.Announce(ctx, actor,
		map[string]any{
			"id":        "https://remote.example/activities/1",
			"published": sharedAt.Format(time.RFC3339),
		},
		map[string]any{"id": localURI},
		nil,
	)
	if err != nil || answer != activitypub.AnswerOK {
		t.Fatalf("the sharing was answered with %q, %v", answer, err)
	}
	sharings := sharingsOf(t, ctx, pool, noteID)
	if len(sharings) != 1 {
		t.Fatalf("the note was shared %d times, want 1", len(sharings))
	}
	moment, err := mid.ParseAID(sharings[0])
	if err != nil {
		t.Fatalf("read the moment the sharing was carried out: %v", err)
	}
	if !moment.Equal(sharedAt.Truncate(time.Second)) {
		t.Fatalf("the sharing was carried out at %v, want %v", moment, sharedAt.Truncate(time.Second))
	}

	// An activity that says it went out before the note it shares existed is
	// left alone.
	answer, err = actions.Announce(ctx, actor,
		map[string]any{
			"id":        "https://remote.example/activities/2",
			"published": writtenAt.Add(-time.Hour).Format(time.RFC3339),
		},
		map[string]any{"id": localURI},
		nil,
	)
	if err != nil || answer != "skip: malformed createdAt" {
		t.Fatalf("the malformed sharing was answered with %q, %v", answer, err)
	}
	if sharings = sharingsOf(t, ctx, pool, noteID); len(sharings) != 1 {
		t.Fatalf("the malformed sharing was carried out all the same: the note was shared %d times, want 1", len(sharings))
	}

	// A sharing that names no moment was carried out when the activity
	// arrived.
	arrivedAt := time.Now().Truncate(time.Millisecond)
	answer, err = actions.Announce(ctx, actor,
		map[string]any{"id": "https://remote.example/activities/3"},
		map[string]any{"id": localURI},
		nil,
	)
	if err != nil || answer != activitypub.AnswerOK {
		t.Fatalf("the sharing without a moment was answered with %q, %v", answer, err)
	}
	if sharings = sharingsOf(t, ctx, pool, noteID); len(sharings) != 2 {
		t.Fatalf("the note was shared %d times, want 2", len(sharings))
	}
	moment, err = mid.ParseAID(sharings[1])
	if err != nil {
		t.Fatalf("read the moment the sharing was carried out: %v", err)
	}
	if moment.Before(arrivedAt) {
		t.Fatalf("the sharing without a moment was carried out at %v, want the moment the activity arrived at or after it", moment)
	}
}
