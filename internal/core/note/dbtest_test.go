//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package note_test

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/notelottery"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/dbtest_test/anAccount-01.sql
var sqlFixturedbtesttestanAccount01 string

//go:embed testdata/sql/dbtest_test/refuseTheCounter-01.sql
var sqlFixturedbtesttestrefuseTheCounter01 string

//go:embed testdata/sql/dbtest_test/refuseTheCounter-02.sql
var sqlFixturedbtesttestrefuseTheCounter02 string

//go:embed testdata/sql/dbtest_test/refuseTheCounter-03.sql
var sqlFixturedbtesttestrefuseTheCounter03 string

//go:embed testdata/sql/dbtest_test/refuseTheCounter-04.sql
var sqlFixturedbtesttestrefuseTheCounter04 string

//go:embed testdata/sql/dbtest_test/TestTheOldNotesAreHiddenFromTheOthers-01.sql
var sqlFixturedbtesttestTestTheOldNotesAreHiddenFromTheOthers01 string

//go:embed testdata/sql/dbtest_test/TestTheZeroSecondLimitHidesTheNote-01.sql
var sqlFixturedbtesttestTestTheZeroSecondLimitHidesTheNote01 string

//go:embed testdata/sql/dbtest_test/TestAChannelModeratorPostsToAManagedChannel-01.sql
var sqlFixturedbtesttestTestAChannelModeratorPostsToAManagedChannel01 string

//go:embed testdata/sql/dbtest_test/TestAChannelModeratorPostsToAManagedChannel-02.sql
var sqlFixturedbtesttestTestAChannelModeratorPostsToAManagedChannel02 string

//go:embed testdata/sql/dbtest_test/TestAClosedThreadTakesNoReply-01.sql
var sqlFixturedbtesttestTestAClosedThreadTakesNoReply01 string

//go:embed testdata/sql/dbtest_test/TestAClosedThreadTakesNoReply-02.sql
var sqlFixturedbtesttestTestAClosedThreadTakesNoReply02 string

//go:embed testdata/sql/dbtest_test/TestAClosedThreadTakesNoReply-03.sql
var sqlFixturedbtesttestTestAClosedThreadTakesNoReply03 string

//go:embed testdata/sql/dbtest_test/TestDeletingTheAnswerLeavesTheQuestionOpen-01.sql
var sqlFixturedbtesttestTestDeletingTheAnswerLeavesTheQuestionOpen01 string

//go:embed testdata/sql/dbtest_test/TestAnArchivedChannelTakesNoNote-01.sql
var sqlFixturedbtesttestTestAnArchivedChannelTakesNoNote01 string

//go:embed testdata/sql/dbtest_test/TestAnArchivedChannelTakesNoNote-02.sql
var sqlFixturedbtesttestTestAnArchivedChannelTakesNoNote02 string

//go:embed testdata/sql/dbtest_test/count-notes.sql
var countNotesSQL string

//go:embed testdata/sql/dbtest_test/user-note-count.sql
var userNoteCountSQL string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// anAccount writes an account down and answers with it.
func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, name string) *sqlc.User {
	return anAccountCreatedAt(t, ctx, pool, name, time.Now())
}

func anEstablishedAccount(t *testing.T, ctx context.Context, pool *db.Pool, name string) *sqlc.User {
	return anAccountCreatedAt(t, ctx, pool, name, time.Now().Add(-8*24*time.Hour))
}

func anAccountCreatedAt(t *testing.T, ctx context.Context, pool *db.Pool, name string, createdAt time.Time) *sqlc.User {
	t.Helper()
	id := mid.AID(createdAt)
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestanAccount01, id, name); err != nil {
		t.Fatalf("write the account %s: %v", name, err)
	}

	account, err := user.NewService(pool, sqlc.New(pool), &config.Config{}).FindByID(ctx, id)
	if err != nil {
		t.Fatalf("read the account %s: %v", name, err)
	}
	return account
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

// errInjected is the failure that a test writes into the queries on purpose.
var errInjected = errors.New("the database is not there")

// failingDBTX fails the queries whose text holds the marker.
//
// It is how a test makes one query fail without a database that is broken:
// the queries of a transaction are handed the transaction itself, so the
// wrapper only sees the queries that run outside of one.
type failingDBTX struct {
	db     sqlc.DBTX
	marker string
}

// Exec fails the matching statements and hands the others over.
func (f *failingDBTX) Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(query, f.marker) {
		return pgconn.CommandTag{}, errInjected
	}
	return f.db.Exec(ctx, query, args...)
}

// Query fails the matching statements and hands the others over.
func (f *failingDBTX) Query(ctx context.Context, query string, args ...any) (pgx.Rows, error) {
	if strings.Contains(query, f.marker) {
		return nil, errInjected
	}
	return f.db.Query(ctx, query, args...)
}

// QueryRow fails the matching statements and hands the others over.
func (f *failingDBTX) QueryRow(ctx context.Context, query string, args ...any) pgx.Row {
	if strings.Contains(query, f.marker) {
		return failingRow{err: errInjected}
	}
	return f.db.QueryRow(ctx, query, args...)
}

// failingRow is the row of a query that failed.
type failingRow struct {
	err error
}

// Scan answers the failure of the query.
func (r failingRow) Scan(...any) error {
	return r.err
}

// refuseTheCounter makes the update of the counter of the accounts fail.
//
// The counter of the author is raised in the transaction of the note, after
// the note is written. A trigger that refuses the update is the way a test
// makes the second statement of the transaction fail without changing the
// code under test.
func refuseTheCounter(t *testing.T, ctx context.Context, pool *db.Pool) {
	t.Helper()

	if _, err := pool.Exec(ctx, sqlFixturedbtesttestrefuseTheCounter01); err != nil {
		t.Fatalf("write the function that refuses the counter: %v", err)
	}
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestrefuseTheCounter02); err != nil {
		t.Fatalf("write the trigger that refuses the counter: %v", err)
	}

	t.Cleanup(func() {
		ctx := context.Background()
		if _, err := pool.Exec(ctx, sqlFixturedbtesttestrefuseTheCounter03); err != nil {
			t.Errorf("drop the trigger: %v", err)
		}
		if _, err := pool.Exec(ctx, sqlFixturedbtesttestrefuseTheCounter04); err != nil {
			t.Errorf("drop the function: %v", err)
		}
	})
}

// TestAFailedCounterLeavesNoNote checks that the note and the counters of the
// author are written in one transaction: a note whose counter cannot be
// raised is a note that is not written at all.
func TestAFailedCounterLeavesNoNote(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")

	refuseTheCounter(t, ctx, pool)

	text := "hello"
	_, err := note.NewService(pool, sqlc.New(pool), &config.Config{}).Create(ctx, alice, note.CreateOptions{Text: &text})
	if err == nil {
		t.Fatal("the note was written although the counter of its author was refused")
	}
	if !strings.Contains(err.Error(), "raise the note count of the author") {
		t.Fatalf("the failure is %q, want the one of the counter", err)
	}

	if got := count(t, ctx, pool, countNotesSQL); got != 0 {
		t.Fatalf("the instance holds %d notes, want none: the transaction was not rolled back", got)
	}
	if got := count(t, ctx, pool, userNoteCountSQL, alice.ID); got != 0 {
		t.Fatalf("the author holds %d notes, want none", got)
	}
}

// TestASpecifiedNoteIsHiddenFromTheAccountsItDoesNotName checks that the body
// of a note that is only for the users it names is hidden from an account it
// does not name, and from a visitor.
func TestASpecifiedNoteIsHiddenFromTheAccountsItDoesNotName(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	carol := anAccount(t, ctx, pool, "carol")

	service := note.NewService(pool, sqlc.New(pool), &config.Config{})

	text := "a secret"
	written, err := service.Create(ctx, alice, note.CreateOptions{
		Text:           &text,
		Visibility:     "specified",
		VisibleUserIDs: []string{bob.ID},
	})
	if err != nil {
		t.Fatalf("write the note: %v", err)
	}

	for _, test := range []struct {
		name   string
		me     *sqlc.User
		hidden bool
	}{
		{name: "the account the note names", me: bob},
		{name: "an account the note does not name", me: carol, hidden: true},
		{name: "a visitor", hidden: true},
	} {
		packed, err := service.Pack(ctx, written, test.me, note.PackOptions{Detail: true})
		if err != nil {
			t.Fatalf("pack the note for %s: %v", test.name, err)
		}

		hidden, _ := packed["isHidden"].(bool)
		if hidden != test.hidden {
			t.Fatalf("the note is hidden for %s is %v, want %v", test.name, hidden, test.hidden)
		}
		if test.hidden {
			if packed["text"] != nil {
				t.Fatalf("the body of the note is read by %s: %q", test.name, packed["text"])
			}
			continue
		}
		body, _ := packed["text"].(*string)
		if body == nil || *body != text {
			t.Fatalf("the body of the note for %s is %v, want %q", test.name, body, text)
		}
	}
}

// TestTheOldNotesAreHiddenFromTheOthers checks the setting of an author that
// hides the notes older than a moment: the packed note and the events of the
// stream, which read their numbers back from the JSON, hide the body from the
// other accounts.
func TestTheOldNotesAreHiddenFromTheOthers(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	hiddenBefore := time.Now().Add(time.Hour).Unix()
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestTheOldNotesAreHiddenFromTheOthers01,
		int32(hiddenBefore), alice.ID); err != nil {
		t.Fatalf("set the hiding of the old notes: %v", err)
	}

	service := note.NewService(pool, sqlc.New(pool), &config.Config{})

	text := "an old note"
	written, err := service.Create(ctx, alice, note.CreateOptions{Text: &text})
	if err != nil {
		t.Fatalf("write the note: %v", err)
	}

	// The author reads the note, so the map holds the body the others may
	// not see.
	packed, err := service.Pack(ctx, written, alice, note.PackOptions{Detail: true})
	if err != nil {
		t.Fatalf("pack the note: %v", err)
	}

	hidden, err := service.Pack(ctx, written, bob, note.PackOptions{Detail: true})
	if err != nil {
		t.Fatalf("pack the note for the other account: %v", err)
	}
	assertHidden(t, "the packed note", hidden)

	assertHiddenInStream(t, ctx, service, "the event of the stream", packed, bob.ID)

	// The hub reads the body of an event back from its JSON, which turns
	// every number into a float64.
	raw, err := json.Marshal(packed)
	if err != nil {
		t.Fatalf("write the event of the stream: %v", err)
	}
	decoded := map[string]any{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("read the event of the stream: %v", err)
	}

	assertHiddenInStream(t, ctx, service, "the event of the stream", decoded, bob.ID)
}

// TestTheZeroSecondLimitHidesTheNote checks that an explicit relative limit
// of zero seconds is not read as the absence of a limit: the row holds null
// when the account set no limit, so zero is a real limit.
func TestTheZeroSecondLimitHidesTheNote(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestTheZeroSecondLimitHidesTheNote01, alice.ID); err != nil {
		t.Fatalf("set the zero limit: %v", err)
	}

	service := note.NewService(pool, sqlc.New(pool), &config.Config{})

	text := "a zero-limit note"
	written, err := service.Create(ctx, alice, note.CreateOptions{Text: &text})
	if err != nil {
		t.Fatalf("write the note: %v", err)
	}

	packed, err := service.Pack(ctx, written, bob, note.PackOptions{Detail: true})
	if err != nil {
		t.Fatalf("pack the note: %v", err)
	}
	assertHidden(t, "the packed note", packed)

	assertHiddenInStream(t, ctx, service, "the event of the stream", packed, bob.ID)
}

// assertHidden checks that a packed note carries no body.
func assertHidden(t *testing.T, name string, packed map[string]any) {
	t.Helper()

	if hidden, _ := packed["isHidden"].(bool); !hidden {
		t.Fatalf("%s is not hidden", name)
	}
	if packed["text"] != nil {
		t.Fatalf("the body of %s is read: %q", name, packed["text"])
	}
}

// assertHiddenInStream checks that the stream hands a packed note with no body.
func assertHiddenInStream(t *testing.T, ctx context.Context, service *note.Service, name string, packed map[string]any, meID string) {
	t.Helper()

	filtered, send, err := service.StreamFilter(ctx, packed, meID, nil)
	if err != nil {
		t.Fatalf("filter %s: %v", name, err)
	}
	if !send {
		return
	}
	assertHidden(t, name, filtered)
}

// TestTheNoteIsWrittenAlthoughTheReadFails checks that the read of the row
// runs in the transaction that writes it: a read that would fail after the
// commit may not fail the call, because the note is there and the caller
// would write it again.
func TestTheNoteIsWrittenAlthoughTheReadFails(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")

	// The queries outside of a transaction fail the read of a note by its
	// identifier, which is the read that used to run after the commit.
	queries := sqlc.New(&failingDBTX{db: pool, marker: "-- name: NoteOfID"})
	service := note.NewService(pool, queries, &config.Config{})

	text := "hello"
	written, err := service.Create(ctx, alice, note.CreateOptions{Text: &text})
	if err != nil {
		t.Fatalf("write the note: %v", err)
	}
	if written == nil || written.ID == "" {
		t.Fatal("the note was written but not answered")
	}

	if got := count(t, ctx, pool, countNotesSQL); got != 1 {
		t.Fatalf("the instance holds %d notes, want the one that was written", got)
	}
}

// TestTheWrittenNoteIsAnsweredAlthoughThePackingFails checks that the answer
// of a note that is already committed is packed from its row when the packing
// cannot read what it needs.
func TestTheWrittenNoteIsAnsweredAlthoughThePackingFails(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")

	// The queries outside of a transaction fail the read of an account, which
	// the packing does and the writing of the note does not.
	queries := sqlc.New(&failingDBTX{db: pool, marker: "-- name: UserOfID"})
	service := note.NewService(pool, queries, &config.Config{})

	text := "hello"
	written, err := service.Create(ctx, alice, note.CreateOptions{Text: &text})
	if err != nil {
		t.Fatalf("write the note: %v", err)
	}

	packed := service.PackCreated(ctx, written, alice)
	if packed["id"] != written.ID {
		t.Fatalf("the answer holds the note %v, want %q", packed["id"], written.ID)
	}
	body, _ := packed["text"].(*string)
	if body == nil || *body != text {
		t.Fatalf("the body of the answer is %v, want %q", body, text)
	}
	author, _ := packed["user"].(map[string]any)
	if author["id"] != alice.ID {
		t.Fatalf("the answer holds the author %v, want %q", author["id"], alice.ID)
	}
}

// TestTheNoteAndTheCounterAreWrittenTogether checks the other side of the same
// rule: a note that is written raises the counter of its author by one.
func TestTheNoteAndTheCounterAreWrittenTogether(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice")

	text := "hello"
	written, err := note.NewService(pool, sqlc.New(pool), &config.Config{}).Create(ctx, alice, note.CreateOptions{Text: &text})
	if err != nil {
		t.Fatalf("write the note: %v", err)
	}
	if written.ID == "" {
		t.Fatal("the note has no identifier")
	}

	if got := count(t, ctx, pool, countNotesSQL); got != 1 {
		t.Fatalf("the instance holds %d notes, want the one that was written", got)
	}
	if got := count(t, ctx, pool, userNoteCountSQL, alice.ID); got != 1 {
		t.Fatalf("the author holds %d notes, want one", got)
	}
}

// TestAChannelModeratorPostsToAManagedChannel checks that the managers rule
// admits the moderator of the channel rather than only a moderator of the
// instance, and still refuses an ordinary member.
func TestAChannelModeratorPostsToAManagedChannel(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	owner := anAccount(t, ctx, pool, "managed owner")
	moderator := anAccount(t, ctx, pool, "managed moderator")
	member := anAccount(t, ctx, pool, "managed member")

	channelID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestAChannelModeratorPostsToAManagedChannel01, channelID, owner.ID); err != nil {
		t.Fatalf("write the channel: %v", err)
	}
	for _, role := range []struct {
		account *sqlc.User
		role    string
	}{
		{moderator, "moderator"},
		{member, "member"},
	} {
		if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestAChannelModeratorPostsToAManagedChannel02, mid.AID(time.Now()), channelID, role.account.ID, role.role); err != nil {
			t.Fatalf("write the member: %v", err)
		}
	}

	service := note.NewService(pool, queries, &config.Config{})

	body := "the moderator writes"
	if _, err := service.Create(ctx, moderator, note.CreateOptions{Text: &body, ChannelID: &channelID}); err != nil {
		t.Fatalf("the moderator wrote to the channel: %v", err)
	}

	refused := "the member writes"
	if _, err := service.Create(ctx, member, note.CreateOptions{Text: &refused, ChannelID: &channelID}); !errors.Is(err, note.ErrPostingNotAllowed) {
		t.Fatalf("the member wrote to the channel: %v", err)
	}
}

// TestAClosedThreadTakesNoReply checks that a closed thread refuses a reply
// to the root and a reply to a reply, because both join the same thread.
func TestAClosedThreadTakesNoReply(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anAccount(t, ctx, pool, "closed author")
	channelID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestAClosedThreadTakesNoReply01, channelID, alice.ID); err != nil {
		t.Fatalf("write the channel: %v", err)
	}

	rootID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestAClosedThreadTakesNoReply02, rootID, alice.ID, channelID); err != nil {
		t.Fatalf("write the thread: %v", err)
	}
	replyID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestAClosedThreadTakesNoReply03, replyID, alice.ID, channelID, rootID); err != nil {
		t.Fatalf("write the reply: %v", err)
	}

	service := note.NewService(pool, queries, &config.Config{})

	body := "to the root"
	if _, err := service.Create(ctx, alice, note.CreateOptions{Text: &body, ReplyID: &rootID}); !errors.Is(err, note.ErrThreadClosed) {
		t.Fatalf("a reply to the closed thread failed with %v", err)
	}

	nested := "to the reply"
	if _, err := service.Create(ctx, alice, note.CreateOptions{Text: &nested, ReplyID: &replyID}); !errors.Is(err, note.ErrThreadClosed) {
		t.Fatalf("a reply to a reply of the closed thread failed with %v", err)
	}
}

// TestDeletingTheAnswerLeavesTheQuestionOpen checks that the accepted answer
// names a note that is there: a deleted reply takes its name out of the root.
func TestDeletingTheAnswerLeavesTheQuestionOpen(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anAccount(t, ctx, pool, "answer deleter")

	rootID := mid.AID(time.Now())
	replyID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestDeletingTheAnswerLeavesTheQuestionOpen01,
		rootID, alice.ID, replyID, replyID); err != nil {
		t.Fatalf("write the thread: %v", err)
	}

	service := note.NewService(pool, queries, &config.Config{})
	reply, err := service.FindByID(ctx, replyID)
	if err != nil || reply == nil {
		t.Fatalf("read the answer: %v", err)
	}
	if err := service.Delete(ctx, reply, true); err != nil {
		t.Fatalf("delete the answer: %v", err)
	}

	root, err := service.FindByID(ctx, rootID)
	if err != nil || root == nil {
		t.Fatalf("read the thread: %v", err)
	}
	if root.AcceptedAnswerID != nil {
		t.Fatalf("the thread still names the deleted answer %q", *root.AcceptedAnswerID)
	}
}

// TestAnArchivedChannelTakesNoNote checks that an archived channel is a
// record. A note that names the channel is refused, and so is a reply that
// inherits the channel from the note it answers.
func TestAnArchivedChannelTakesNoNote(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	alice := anAccount(t, ctx, pool, "archived")

	channelID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestAnArchivedChannelTakesNoNote01, channelID, alice.ID); err != nil {
		t.Fatalf("write the channel: %v", err)
	}

	parentID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestAnArchivedChannelTakesNoNote02, parentID, alice.ID, channelID); err != nil {
		t.Fatalf("write the note of the channel: %v", err)
	}

	service := note.NewService(pool, queries, &config.Config{})

	body := "into the channel"
	if _, err := service.Create(ctx, alice, note.CreateOptions{Text: &body, ChannelID: &channelID}); !errors.Is(err, note.ErrNoSuchChannel) {
		t.Fatalf("a note of the archived channel failed with %v, want the channel error", err)
	}

	reply := "into the thread"
	if _, err := service.Create(ctx, alice, note.CreateOptions{Text: &reply, ReplyID: &parentID}); !errors.Is(err, note.ErrPostingNotAllowed) {
		t.Fatalf("a reply in the archived channel failed with %v, want the posting error", err)
	}

	if got := count(t, ctx, pool, countNotesSQL); got != 1 {
		t.Fatalf("the channel holds %d notes, want the one it had", got)
	}
}

func TestCreatingALotteryNoteWritesBothRecordsTogether(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anEstablishedAccount(t, ctx, pool, "lottery owner")
	body := "A local lottery"
	now := time.Now().UTC().Truncate(time.Microsecond)
	service := note.NewService(pool, sqlc.New(pool), &config.Config{})

	written, err := service.Create(ctx, alice, note.CreateOptions{
		Text: &body,
		Lottery: &note.LotteryOptions{
			WinnerCount: 2,
			EndsAt:      now.Add(time.Hour),
		},
	})
	if err != nil {
		t.Fatalf("create lottery note: %v", err)
	}
	if !written.LocalOnly || written.Visibility != "public" {
		t.Fatalf("lottery note has visibility %q and local-only %t", written.Visibility, written.LocalOnly)
	}
	if got := count(t, ctx, pool, `SELECT count(*) FROM public.note_lottery WHERE note_id = $1`, written.ID); got != 1 {
		t.Fatalf("lottery count for note %s is %d, want 1", written.ID, got)
	}
	if got := count(t, ctx, pool, `SELECT count(*) FROM public.note_lottery_audit a JOIN public.note_lottery l ON l.id = a.lottery_id WHERE l.note_id = $1 AND a.action = 'created'`, written.ID); got != 1 {
		t.Fatalf("creation audit count for note %s is %d, want 1", written.ID, got)
	}

	privateBody := "must be rejected"
	if _, err := service.Create(ctx, alice, note.CreateOptions{
		Text:       &privateBody,
		Visibility: "followers",
		Lottery: &note.LotteryOptions{
			WinnerCount: 1,
			EndsAt:      now.Add(2 * time.Hour),
		},
	}); !errors.Is(err, note.ErrInvalidLotteryNote) {
		t.Fatalf("private lottery note error is %v, want %v", err, note.ErrInvalidLotteryNote)
	}
	if got := count(t, ctx, pool, `SELECT count(*) FROM public.note WHERE "text" = $1`, privateBody); got != 0 {
		t.Fatalf("a rejected lottery note left %d notes behind", got)
	}
}

func TestDeletingLotteryNoteCancelsTheActivityInTheSameTransaction(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anEstablishedAccount(t, ctx, pool, "lottery delete owner")
	now := time.Now().UTC().Truncate(time.Microsecond)
	body := "lottery to delete"
	service := note.NewService(pool, sqlc.New(pool), &config.Config{})
	written, err := service.Create(ctx, alice, note.CreateOptions{
		Text: &body,
		Lottery: &note.LotteryOptions{
			WinnerCount: 1,
			EndsAt:      now.Add(time.Hour),
		},
	})
	if err != nil {
		t.Fatalf("create lottery note: %v", err)
	}
	var lotteryID string
	if err := pool.QueryRow(ctx, `SELECT id FROM public.note_lottery WHERE note_id = $1`, written.ID).Scan(&lotteryID); err != nil {
		t.Fatalf("read lottery ID: %v", err)
	}

	wrongOwner := *written
	wrongOwner.UserID = mid.AID(time.Now())
	if err := service.Delete(ctx, &wrongOwner, true); !errors.Is(err, note.ErrNoteGone) {
		t.Fatalf("delete with the wrong owner error is %v, want note gone", err)
	}
	var state string
	if err := pool.QueryRow(ctx, `SELECT state FROM public.note_lottery WHERE id = $1`, lotteryID).Scan(&state); err != nil || state != notelottery.StateOpen {
		t.Fatalf("failed delete left activity state %q, error %v; want open", state, err)
	}
	if got := count(t, ctx, pool, `SELECT count(*) FROM public.note_lottery_audit WHERE lottery_id = $1 AND action = 'note_deleted'`, lotteryID); got != 0 {
		t.Fatalf("failed delete wrote %d note_deleted audit events", got)
	}

	if err := service.Delete(ctx, written, true); err != nil {
		t.Fatalf("delete lottery note: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT state FROM public.note_lottery WHERE id = $1 AND note_id IS NULL`, lotteryID).Scan(&state); err != nil || state != notelottery.StateCancelled {
		t.Fatalf("deleted note left activity state %q, error %v; want cancelled", state, err)
	}
	if got := count(t, ctx, pool, `SELECT count(*) FROM public.note_lottery_audit WHERE lottery_id = $1 AND action = 'note_deleted'`, lotteryID); got != 1 {
		t.Fatalf("successful delete wrote %d note_deleted audit events, want 1", got)
	}
}

func TestLotteryNotePackingShowsOnlyPublicParticipationState(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anEstablishedAccount(t, ctx, pool, "lottery pack owner")
	bob := anAccount(t, ctx, pool, "lottery pack participant")
	now := time.Now().UTC().Truncate(time.Microsecond)
	body := "packed lottery"
	queries := sqlc.New(pool)
	notes := note.NewService(pool, queries, &config.Config{})
	written, err := notes.Create(ctx, alice, note.CreateOptions{
		Text: &body,
		Lottery: &note.LotteryOptions{
			WinnerCount: 1,
			EndsAt:      now.Add(time.Hour),
		},
	})
	if err != nil {
		t.Fatalf("create lottery note: %v", err)
	}
	var lotteryID string
	if err := pool.QueryRow(ctx, `SELECT id FROM public.note_lottery WHERE note_id = $1`, written.ID).Scan(&lotteryID); err != nil {
		t.Fatalf("read lottery ID: %v", err)
	}
	if _, err := notelottery.NewService(pool, queries).JoinWithCredential(ctx, lotteryID, bob.ID, now); err != nil {
		t.Fatalf("join lottery: %v", err)
	}

	for _, test := range []struct {
		name string
		me   *sqlc.User
		mine bool
	}{
		{name: "visitor"},
		{name: "participant", me: bob, mine: true},
	} {
		packed, err := notes.Pack(ctx, written, test.me, note.PackOptions{Detail: true})
		if err != nil {
			t.Fatalf("pack lottery note for %s: %v", test.name, err)
		}
		lottery, ok := packed["lottery"].(map[string]any)
		if !ok {
			t.Fatalf("packed note for %s has no lottery object: %v", test.name, packed["lottery"])
		}
		if lottery["participantCount"] != int64(1) {
			t.Errorf("packed participant count for %s is %v, want 1", test.name, lottery["participantCount"])
		}
		if _, present := lottery["credential"]; present {
			t.Errorf("packed lottery exposes a participation credential to %s", test.name)
		}
		if test.me == nil {
			if _, present := lottery["myParticipation"]; present {
				t.Error("anonymous packed lottery exposes a private participation state")
			}
		} else if lottery["myParticipation"] != test.mine {
			t.Errorf("myParticipation for %s is %v, want %t", test.name, lottery["myParticipation"], test.mine)
		}
	}
}
