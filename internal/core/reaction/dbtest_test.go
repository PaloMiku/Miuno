//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package reaction_test

import (
	"context"
	_ "embed"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/reaction"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/dbtest_test/anAccount-01.sql
var sqlFixturedbtesttestanAccount01 string

//go:embed testdata/sql/dbtest_test/aProfile-01.sql
var sqlFixturedbtesttestaProfile01 string

//go:embed testdata/sql/dbtest_test/refuseTheCounts-01.sql
var sqlFixturedbtesttestrefuseTheCounts01 string

//go:embed testdata/sql/dbtest_test/refuseTheCounts-02.sql
var sqlFixturedbtesttestrefuseTheCounts02 string

//go:embed testdata/sql/dbtest_test/refuseTheCounts-03.sql
var sqlFixturedbtesttestrefuseTheCounts03 string

//go:embed testdata/sql/dbtest_test/refuseTheCounts-04.sql
var sqlFixturedbtesttestrefuseTheCounts04 string

//go:embed testdata/sql/dbtest_test/refuseTheNotifications-01.sql
var sqlFixturedbtesttestrefuseTheNotifications01 string

//go:embed testdata/sql/dbtest_test/refuseTheNotifications-02.sql
var sqlFixturedbtesttestrefuseTheNotifications02 string

//go:embed testdata/sql/dbtest_test/refuseTheNotifications-03.sql
var sqlFixturedbtesttestrefuseTheNotifications03 string

//go:embed testdata/sql/dbtest_test/refuseTheNotifications-04.sql
var sqlFixturedbtesttestrefuseTheNotifications04 string

//go:embed testdata/sql/dbtest_test/TestAFailedCountLeavesTheOldReaction-01.sql
var sqlFixturedbtesttestTestAFailedCountLeavesTheOldReaction01 string

//go:embed testdata/sql/dbtest_test/count-reactions.sql
var countReactionsSQL string

//go:embed testdata/sql/dbtest_test/count-notes-with-reactions.sql
var countNotesWithReactionsSQL string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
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

// aNote writes a note of the account down and answers with it.
func aNote(t *testing.T, ctx context.Context, pool *db.Pool, author *sqlc.User) *sqlc.Note {
	t.Helper()

	text := "a note that holds a reaction"
	written, err := note.NewService(pool, sqlc.New(pool), &config.Config{}).Create(ctx, author, note.CreateOptions{Text: &text})
	if err != nil {
		t.Fatalf("write the note: %v", err)
	}
	return written
}

// aProfile writes the profile of the account down, the way an account
// that has used the instance once holds one.
func aProfile(t *testing.T, ctx context.Context, pool *db.Pool, account *sqlc.User) {
	t.Helper()

	if _, err := pool.Exec(ctx, sqlFixturedbtesttestaProfile01, account.ID); err != nil {
		t.Fatalf("write the profile of %s: %v", account.Username, err)
	}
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

// refuseTheCounts makes the movement of the counters of a note fail.
//
// The counters of a reaction ride the row of the note, after the row of
// the reaction is written. A trigger that refuses the update is the way
// a test makes the second statement fail without changing the code under
// test.
func refuseTheCounts(t *testing.T, ctx context.Context, pool *db.Pool) {
	t.Helper()

	if _, err := pool.Exec(ctx, sqlFixturedbtesttestrefuseTheCounts01); err != nil {
		t.Fatalf("write the function that refuses the counts: %v", err)
	}
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestrefuseTheCounts02); err != nil {
		t.Fatalf("write the trigger that refuses the counts: %v", err)
	}

	t.Cleanup(func() {
		ctx := context.Background()
		if _, err := pool.Exec(ctx, sqlFixturedbtesttestrefuseTheCounts03); err != nil {
			t.Errorf("drop the trigger: %v", err)
		}
		if _, err := pool.Exec(ctx, sqlFixturedbtesttestrefuseTheCounts04); err != nil {
			t.Errorf("drop the function: %v", err)
		}
	})
}

// refuseTheNotifications makes the writing of a notification fail.
//
// The telling of the author happens after the reaction is on the disk. A
// trigger that refuses the insert is the way a test makes that step fail
// without changing the code under test.
func refuseTheNotifications(t *testing.T, ctx context.Context, pool *db.Pool) {
	t.Helper()

	if _, err := pool.Exec(ctx, sqlFixturedbtesttestrefuseTheNotifications01); err != nil {
		t.Fatalf("write the function that refuses the notifications: %v", err)
	}
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestrefuseTheNotifications02); err != nil {
		t.Fatalf("write the trigger that refuses the notifications: %v", err)
	}

	t.Cleanup(func() {
		ctx := context.Background()
		if _, err := pool.Exec(ctx, sqlFixturedbtesttestrefuseTheNotifications03); err != nil {
			t.Errorf("drop the trigger: %v", err)
		}
		if _, err := pool.Exec(ctx, sqlFixturedbtesttestrefuseTheNotifications04); err != nil {
			t.Errorf("drop the function: %v", err)
		}
	})
}

// TestAFailedCountLeavesNoReaction checks that the row of the reaction and
// the counters of the note are written in one transaction: a reaction
// whose counters cannot move is a reaction that is not written at all.
func TestAFailedCountLeavesNoReaction(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	written := aNote(t, ctx, pool, alice)

	refuseTheCounts(t, ctx, pool)

	err := reaction.NewService(pool, sqlc.New(pool), &config.Config{}).Create(ctx, bob, written, "👍")
	if err == nil {
		t.Fatal("the reaction was written although the counters of its note were refused")
	}
	if !strings.Contains(err.Error(), "count the reaction") {
		t.Fatalf("the failure is %q, want the one of the counters", err)
	}

	if got := count(t, ctx, pool, countReactionsSQL); got != 0 {
		t.Fatalf("the note holds %d reactions, want none: the transaction was not rolled back", got)
	}
	if got := count(t, ctx, pool, countNotesWithReactionsSQL); got != 0 {
		t.Fatalf("%d notes hold counts, want none", got)
	}
}

// TestAFailedCountLeavesTheOldReaction checks that the taking back of the
// replaced reaction and the writing of the new one are one transaction: a
// replacement whose counters cannot move leaves the reaction it had.
func TestAFailedCountLeavesTheOldReaction(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	written := aNote(t, ctx, pool, alice)
	service := reaction.NewService(pool, sqlc.New(pool), &config.Config{})

	if err := service.Create(ctx, bob, written, "👍"); err != nil {
		t.Fatalf("write the first reaction: %v", err)
	}

	refuseTheCounts(t, ctx, pool)

	if err := service.Create(ctx, bob, written, "❤"); err == nil {
		t.Fatal("the replacement was written although the counters of its note were refused")
	}

	var kept string
	if err := pool.QueryRow(ctx, sqlFixturedbtesttestTestAFailedCountLeavesTheOldReaction01).Scan(&kept); err != nil {
		t.Fatalf("read the reaction that the note keeps: %v", err)
	}
	if kept != "👍" {
		t.Fatalf("the note keeps the reaction %q, want the one it had before the replacement", kept)
	}
}

// TestAFailedNotificationLeavesTheReaction checks that the telling of the
// author is a step after the reaction: a telling that fails is a notice in
// the log, and not a failure the caller hears, which would react a second
// time.
func TestAFailedNotificationLeavesTheReaction(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	written := aNote(t, ctx, pool, alice)
	aProfile(t, ctx, pool, alice)

	refuseTheNotifications(t, ctx, pool)

	err := reaction.NewService(pool, sqlc.New(pool), &config.Config{}).Create(ctx, bob, written, "👍")
	if err != nil {
		t.Fatalf("the caller heard the failure of the telling: %v", err)
	}
	if got := count(t, ctx, pool, countReactionsSQL); got != 1 {
		t.Fatalf("the note holds %d reactions, want the one the caller gave", got)
	}
}
