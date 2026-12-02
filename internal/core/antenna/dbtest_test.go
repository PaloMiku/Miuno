//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package antenna_test

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/antenna"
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

//go:embed testdata/sql/dbtest_test/aNoteWithAFile-01.sql
var sqlFixturedbtesttestaNoteWithAFile01 string

//go:embed testdata/sql/dbtest_test/aUserList-01.sql
var sqlFixturedbtesttestaUserList01 string

//go:embed testdata/sql/dbtest_test/aListMember-01.sql
var sqlFixturedbtesttestaListMember01 string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// aService returns the service of the antennas of the instance.
//
// The host of the instance is the one the accounts of these tests are of, so
// that the address of an account of the instance is the address the antenna
// compares.
func aService(pool *db.Pool) *antenna.Service {
	return antenna.NewService(pool, sqlc.New(pool), &config.Config{Host: "example.test"})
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

// aNoteWithAFile writes a note that holds a file down.
func aNoteWithAFile(t *testing.T, ctx context.Context, pool *db.Pool, author *sqlc.User, text string) string {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestaNoteWithAFile01, id, author.ID, text, mid.AID(time.Now())); err != nil {
		t.Fatalf("write the note %q with a file: %v", text, err)
	}
	return id
}

// aUserList writes a list of accounts of the owner down.
func aUserList(t *testing.T, ctx context.Context, pool *db.Pool, owner *sqlc.User, name string) string {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestaUserList01, id, owner.ID, name); err != nil {
		t.Fatalf("write the list %q: %v", name, err)
	}
	return id
}

// aMember puts an account in a list of accounts.
func aMember(t *testing.T, ctx context.Context, pool *db.Pool, listID string, member *sqlc.User) {
	t.Helper()

	if _, err := pool.Exec(ctx, sqlFixturedbtesttestaListMember01, mid.AID(time.Now()), member.ID, listID); err != nil {
		t.Fatalf("put %s in the list: %v", member.Username, err)
	}
}

// anAntenna makes an antenna and answers with it.
func anAntenna(t *testing.T, ctx context.Context, service *antenna.Service, owner *sqlc.User, params antenna.Params) *sqlc.Antenna {
	t.Helper()

	created, err := service.Create(ctx, owner, params, 5)
	if err != nil {
		t.Fatalf("make the antenna %q: %v", params.Name, err)
	}
	return created
}

// theNotes reads a page of the notes of an antenna.
func theNotes(t *testing.T, ctx context.Context, service *antenna.Service, owner *sqlc.User, found *sqlc.Antenna) []string {
	t.Helper()

	notes, err := service.Notes(ctx, owner, found, antenna.NoteOptions{Limit: 10})
	if err != nil {
		t.Fatalf("read the notes of the antenna: %v", err)
	}

	ids := make([]string, 0, len(notes))
	for _, note := range notes {
		ids = append(ids, note.ID)
	}
	return ids
}

// TestAnAntennaReadsTheNotesOfTheAccountsItNames checks the source users.
//
// The antenna watches the accounts it names and nothing else: the notes of the
// owner of the antenna are not the notes of an account it names, and the notes
// of an account that it does not name stay out even when they hold the words.
func TestAnAntennaReadsTheNotesOfTheAccountsItNames(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	carol := anAccount(t, ctx, pool, "carol")

	found := anAntenna(t, ctx, service, alice, antenna.Params{
		Name:     "the notes of bob",
		Src:      antenna.SrcUsers,
		Users:    []string{"bob"},
		Keywords: [][]string{{"hello"}},
	})

	wanted := aNote(t, ctx, pool, bob, "hello there")
	aNote(t, ctx, pool, bob, "goodbye")
	aNote(t, ctx, pool, carol, "hello there")
	aNote(t, ctx, pool, alice, "hello from the owner")

	ids := theNotes(t, ctx, service, alice, found)
	if len(ids) != 1 || ids[0] != wanted {
		t.Fatalf("the antenna answers %v, the note of bob is %s", ids, wanted)
	}
}

// TestTheWordsOfAnAntennaKeepTheNotesOut checks the two groups of words.
//
// A word of the antenna is looked for in the note, and a note that holds one of
// the words the antenna leaves out stays out.
func TestTheWordsOfAnAntennaKeepTheNotesOut(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")

	found := anAntenna(t, ctx, service, alice, antenna.Params{
		Name:            "the notes of the instance",
		Src:             antenna.SrcAll,
		Keywords:        [][]string{{"hello"}},
		ExcludeKeywords: [][]string{{"spam"}},
	})

	wanted := aNote(t, ctx, pool, alice, "hello there")
	aNote(t, ctx, pool, alice, "hello spam")
	aNote(t, ctx, pool, alice, "goodbye")

	ids := theNotes(t, ctx, service, alice, found)
	if len(ids) != 1 || ids[0] != wanted {
		t.Fatalf("the antenna answers %v, the note of the instance is %s", ids, wanted)
	}
}

// TestAnAntennaOfAListWatchesTheMembersOfTheList checks the source list.
//
// The members are read from the list, and an account that left the list is no
// member any more.
func TestAnAntennaOfAListWatchesTheMembersOfTheList(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	carol := anAccount(t, ctx, pool, "carol")

	list := aUserList(t, ctx, pool, alice, "the accounts I read")
	aMember(t, ctx, pool, list, bob)

	found := anAntenna(t, ctx, service, alice, antenna.Params{
		Name:       "the list I read",
		Src:        antenna.SrcList,
		UserListID: &list,
		Keywords:   [][]string{{"hello"}},
	})

	wanted := aNote(t, ctx, pool, bob, "hello from a member")
	aNote(t, ctx, pool, carol, "hello from another account")

	ids := theNotes(t, ctx, service, alice, found)
	if len(ids) != 1 || ids[0] != wanted {
		t.Fatalf("the antenna answers %v, the note of the member is %s", ids, wanted)
	}
}

// TestAnAntennaOfTheFilesOnlyKeepsTheNotesThatHoldOne checks the flag withFile.
func TestAnAntennaOfTheFilesOnlyKeepsTheNotesThatHoldOne(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")

	found := anAntenna(t, ctx, service, alice, antenna.Params{
		Name:     "the notes with a file",
		Src:      antenna.SrcAll,
		Keywords: [][]string{{"hello"}},
		WithFile: true,
	})

	aNote(t, ctx, pool, alice, "hello without a file")
	wanted := aNoteWithAFile(t, ctx, pool, alice, "hello with a file")

	ids := theNotes(t, ctx, service, alice, found)
	if len(ids) != 1 || ids[0] != wanted {
		t.Fatalf("the antenna answers %v, the note with the file is %s", ids, wanted)
	}
}

// TestAnAccountMayNotOwnMoreAntennasThanItsRoleAllows checks the limit.
//
// The limit comes from the role of the account, which the endpoint reads: the
// service refuses the antenna that is over it.
func TestAnAccountMayNotOwnMoreAntennasThanItsRoleAllows(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	params := antenna.Params{Name: "one", Src: antenna.SrcAll, Keywords: [][]string{{"hello"}}}

	if _, err := service.Create(ctx, alice, params, 1); err != nil {
		t.Fatalf("make the first antenna: %v", err)
	}
	if _, err := service.Create(ctx, alice, params, 1); !errors.Is(err, antenna.ErrTooManyAntennas) {
		t.Fatalf("the second antenna was made, the answer was %v", err)
	}

	// An antenna of no word watches every note, which is not an antenna.
	empty := antenna.Params{Name: "empty", Src: antenna.SrcAll}
	if _, err := service.Create(ctx, alice, empty, 5); !errors.Is(err, antenna.ErrEmptyKeyword) {
		t.Fatalf("an antenna of no word was made, the answer was %v", err)
	}

	// The list an antenna watches has to be a list of its owner.
	stranger := anAccount(t, ctx, pool, "stranger")
	theirs := aUserList(t, ctx, pool, stranger, "a list of another account")
	borrowed := antenna.Params{
		Name:       "borrowed",
		Src:        antenna.SrcList,
		UserListID: &theirs,
		Keywords:   [][]string{{"hello"}},
	}
	if _, err := service.Create(ctx, alice, borrowed, 5); !errors.Is(err, antenna.ErrNoSuchUserList) {
		t.Fatalf("an antenna of a list of another account was made, the answer was %v", err)
	}
}

// TestAnAntennaOfAnotherAccountIsNotRead checks the ownership.
//
// Every read and every change of an antenna asks for the owner, and an antenna
// of another account is not there as far as the caller is concerned.
func TestAnAntennaOfAnotherAccountIsNotRead(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	found := anAntenna(t, ctx, service, alice, antenna.Params{
		Name:     "mine",
		Src:      antenna.SrcAll,
		Keywords: [][]string{{"hello"}},
	})

	if _, err := service.Show(ctx, bob.ID, found.ID); !errors.Is(err, antenna.ErrNoSuchAntenna) {
		t.Fatalf("the antenna of alice is read by bob, the answer was %v", err)
	}
	if _, err := service.Notes(ctx, bob, found, antenna.NoteOptions{Limit: 10}); !errors.Is(err, antenna.ErrNoSuchAntenna) {
		t.Fatalf("the notes of the antenna of alice are read by bob, the answer was %v", err)
	}
	if err := service.Delete(ctx, bob.ID, found.ID); !errors.Is(err, antenna.ErrNoSuchAntenna) {
		t.Fatalf("the antenna of alice is deleted by bob, the answer was %v", err)
	}

	theirs, err := service.List(ctx, bob.ID)
	if err != nil {
		t.Fatalf("read the antennas of bob: %v", err)
	}
	if len(theirs) != 0 {
		t.Fatalf("bob owns %d antennas, he owns none", len(theirs))
	}

	// The antenna is still there for its owner.
	if _, err := service.Show(ctx, alice.ID, found.ID); err != nil {
		t.Fatalf("the antenna of alice is gone: %v", err)
	}
}

// TestTheRulesOfAnAntennaAreReadForTheStream checks the rules of a channel.
//
// The channel of an antenna matches the notes that the stream publishes, so the
// rules are read once for the subscription: the words, the accounts and the
// members of the list have to be there.
func TestTheRulesOfAnAntennaAreReadForTheStream(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	list := aUserList(t, ctx, pool, alice, "the accounts I read")
	aMember(t, ctx, pool, list, bob)

	ofTheList := anAntenna(t, ctx, service, alice, antenna.Params{
		Name:       "the list",
		Src:        antenna.SrcList,
		UserListID: &list,
		Keywords:   [][]string{{"hello", ""}, {""}},
	})

	rules, err := service.RulesOf(ctx, ofTheList)
	if err != nil {
		t.Fatalf("read the rules of the antenna: %v", err)
	}
	if !rules.Members[bob.ID] {
		t.Error("the member of the list is not one of the rules")
	}
	if len(rules.Keywords) != 1 || len(rules.Keywords[0]) != 1 || rules.Keywords[0][0] != "hello" {
		t.Errorf("the words of the antenna are %v, the empty ones are not words", rules.Keywords)
	}

	ofTheAccounts := anAntenna(t, ctx, service, alice, antenna.Params{
		Name:     "the accounts",
		Src:      antenna.SrcUsers,
		Users:    []string{"bob"},
		Keywords: [][]string{{"hello"}},
	})

	rules, err = service.RulesOf(ctx, ofTheAccounts)
	if err != nil {
		t.Fatalf("read the rules of the second antenna: %v", err)
	}
	if !rules.Users["bob@example.test"] {
		t.Errorf("the accounts of the antenna are %v, bob is addressed with the host of the instance", rules.Users)
	}
}
