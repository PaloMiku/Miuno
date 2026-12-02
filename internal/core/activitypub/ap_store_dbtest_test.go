//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	_ "embed"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/pollqueue"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

//go:embed testdata/sql/ap_store_dbtest_test/TestTheEndOfAQuestionOfAnotherInstanceIsPutIntoTheQueue-01.sql
var sqlFixtureapstoredbtesttestTestTheEndOfAQuestionOfAnotherInstanceIsPutIntoTheQueue01 string

//go:embed testdata/sql/ap_store_dbtest_test/TestTheEndOfAQuestionOfAnotherInstanceIsPutIntoTheQueue-02.sql
var sqlFixtureapstoredbtesttestTestTheEndOfAQuestionOfAnotherInstanceIsPutIntoTheQueue02 string

//go:embed testdata/sql/ap_store_dbtest_test/TestRemoteAccountsRegisterTheirInstance-01.sql
var sqlFixtureapstoredbtesttestTestRemoteAccountsRegisterTheirInstance01 string

//go:embed testdata/sql/ap_store_dbtest_test/TestRemoteAccountsRegisterTheirInstance-02.sql
var sqlFixtureapstoredbtesttestTestRemoteAccountsRegisterTheirInstance02 string

//go:embed testdata/sql/ap_store_dbtest_test/TestRemoteInstanceMigrationRestoresExistingAccounts-01.sql
var sqlFixtureapstoredbtesttestTestRemoteInstanceMigrationRestoresExistingAccounts01 string

//go:embed testdata/sql/ap_store_dbtest_test/TestRemoteInstanceMigrationRestoresExistingAccounts-02.sql
var sqlFixtureapstoredbtesttestTestRemoteInstanceMigrationRestoresExistingAccounts02 string

//go:embed testdata/sql/ap_store_dbtest_test/TestRemoteInstanceMigrationRestoresExistingAccounts-03.sql
var sqlFixtureapstoredbtesttestTestRemoteInstanceMigrationRestoresExistingAccounts03 string

//go:embed testdata/sql/ap_store_dbtest_test/TestRemoteInstanceMigrationRestoresExistingAccounts-04.sql
var sqlFixtureapstoredbtesttestTestRemoteInstanceMigrationRestoresExistingAccounts04 string

//go:embed testdata/sql/ap_store_dbtest_test/TestRemoteInstanceMigrationRestoresExistingAccounts-05.sql
var sqlFixtureapstoredbtesttestTestRemoteInstanceMigrationRestoresExistingAccounts05 string

//go:embed testdata/sql/ap_store_dbtest_test/TestTheFeaturedNotesOfAnAccountReplaceThePins-01.sql
var sqlFixtureapstoredbtesttestTestTheFeaturedNotesOfAnAccountReplaceThePins01 string

//go:embed testdata/sql/ap_store_dbtest_test/TestTheHealthOfAnInstanceIsWrittenByTheDeliveries-01.sql
var sqlFixtureapstoredbtesttestTestTheHealthOfAnInstanceIsWrittenByTheDeliveries01 string

//go:embed testdata/sql/ap_store_dbtest_test/TestTheHealthOfAnInstanceIsWrittenByTheDeliveries-02.sql
var sqlFixtureapstoredbtesttestTestTheHealthOfAnInstanceIsWrittenByTheDeliveries02 string

//go:embed testdata/sql/ap_store_dbtest_test/TestTheHealthOfAnInstanceIsWrittenByTheDeliveries-03.sql
var sqlFixtureapstoredbtesttestTestTheHealthOfAnInstanceIsWrittenByTheDeliveries03 string

//go:embed testdata/sql/ap_store_dbtest_test/TestTheHealthOfAnInstanceIsWrittenByTheDeliveries-04.sql
var sqlFixtureapstoredbtesttestTestTheHealthOfAnInstanceIsWrittenByTheDeliveries04 string

//go:embed testdata/sql/ap_store_dbtest_test/TestTheHealthOfAnInstanceIsWrittenByTheDeliveries-05.sql
var sqlFixtureapstoredbtesttestTestTheHealthOfAnInstanceIsWrittenByTheDeliveries05 string

//go:embed testdata/sql/ap_store_dbtest_test/TestTheReceiptOfAnActivityIsWrittenDown-01.sql
var sqlFixtureapstoredbtesttestTestTheReceiptOfAnActivityIsWrittenDown01 string

//go:embed testdata/sql/ap_store_dbtest_test/TestTheReceiptOfAnActivityIsWrittenDown-02.sql
var sqlFixtureapstoredbtesttestTestTheReceiptOfAnActivityIsWrittenDown02 string

//go:embed testdata/sql/ap_store_dbtest_test/TestTheChartsOfTheFederationHoldTheTraffic-01.sql
var sqlFixtureapstoredbtesttestTestTheChartsOfTheFederationHoldTheTraffic01 string

//go:embed testdata/sql/ap_store_dbtest_test/TestTheChartsOfTheFederationHoldTheTraffic-02.sql
var sqlFixtureapstoredbtesttestTestTheChartsOfTheFederationHoldTheTraffic02 string

//go:embed testdata/sql/ap_store_dbtest_test/TestTheEmojisHoldTheIdentifierTheWayTheWritingNamesIt-01.sql
var sqlFixtureapstoredbtesttestTestTheEmojisHoldTheIdentifierTheWayTheWritingNamesIt01 string

//go:embed testdata/sql/ap_store_dbtest_test/TestTheEmojisHoldTheIdentifierTheWayTheWritingNamesIt-02.sql
var sqlFixtureapstoredbtesttestTestTheEmojisHoldTheIdentifierTheWayTheWritingNamesIt02 string

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

// stubEndedPoll holds the tellings of the ends of polls that the store put
// into the queue of the instance.
type stubEndedPoll struct {
	queue.Backend

	// names holds the identifier of the note of every telling.
	names []string

	// delays holds the wait of every telling, from the moment it was put
	// into the queue to the moment the poll ends.
	delays []time.Duration
}

func (s *stubEndedPoll) Add(ctx context.Context, queueName string, name string, data any, opts queue.Options) (*queue.Job, error) {
	if queueName == pollqueue.QueueEndedPollNotification {
		s.names = append(s.names, name)
		s.delays = append(s.delays, opts.Delay)
	}
	return &queue.Job{ID: name}, nil
}

// TestTheEndOfAQuestionOfAnotherInstanceIsPutIntoTheQueue checks that the
// store of the notes of the other instances puts the telling of the end of
// a question into the queue of the instance when the question ends, and
// that it puts no telling for a question that never ends.
//
// The upstream backend writes the note of another instance through the
// service of the notes of it, and that service puts the telling of the end
// of the question of it into the queue of the notifications of the ended
// polls, whatever instance the note came from: an account of the instance
// may vote for the question, and the telling of the end of it reaches the
// accounts that voted for it when the question ends.
//
// Source: packages/backend/src/core/NoteCreateService.ts,
// packages/backend/src/core/activitypub/models/ApNoteService.ts
func TestTheEndOfAQuestionOfAnotherInstanceIsPutIntoTheQueue(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)

	if _, err := pool.Exec(ctx, sqlFixtureapstoredbtesttestTestTheEndOfAQuestionOfAnotherInstanceIsPutIntoTheQueue01); err != nil {
		t.Fatalf("write the account of the author: %v", err)
	}

	expiresAt := time.Now().Add(time.Hour)
	queueStub := &stubEndedPoll{}
	store := &SQLNoteStore{Pool: pool, Config: nil, Queue: queueStub}

	if err := store.InsertNote(ctx, RemoteNote{
		ID:         "noteEnded",
		UserID:     "authorRemote",
		URI:        "https://remote.example/notes/noteEnded",
		UserHost:   pointerOf("remote.example"),
		Visibility: "public",
		HasPoll:    true,
		Mentions:   []string{},
		Emojis:     []string{},
		Tags:       []string{},
		Poll: &RemotePoll{
			NoteID:    "noteEnded",
			UserID:    "authorRemote",
			Choices:   []string{"apples", "pears"},
			Votes:     []int{3, 1},
			ExpiresAt: &expiresAt,
		},
	}); err != nil {
		t.Fatalf("write the note of another instance: %v", err)
	}

	// The telling names the note the way the database of the instance knows
	// it, and the identifier of the database is the one the store minted
	// from the moment of the creation of the note.
	var endedNoteID string
	if err := pool.QueryRow(ctx, sqlFixtureapstoredbtesttestTestTheEndOfAQuestionOfAnotherInstanceIsPutIntoTheQueue02,
		"https://remote.example/notes/noteEnded").Scan(&endedNoteID); err != nil {
		t.Fatalf("read the note that was written: %v", err)
	}

	if err := store.InsertNote(ctx, RemoteNote{
		ID:         "noteEndless",
		UserID:     "authorRemote",
		URI:        "https://remote.example/notes/noteEndless",
		UserHost:   pointerOf("remote.example"),
		Visibility: "public",
		HasPoll:    true,
		Mentions:   []string{},
		Emojis:     []string{},
		Tags:       []string{},
		Poll: &RemotePoll{
			NoteID:  "noteEndless",
			UserID:  "authorRemote",
			Choices: []string{"apples", "pears"},
			Votes:   []int{3, 1},
		},
	}); err != nil {
		t.Fatalf("write the note of another instance: %v", err)
	}

	if len(queueStub.names) != 1 || queueStub.names[0] != endedNoteID {
		t.Fatalf("the tellings hold %v, want the telling of %s", queueStub.names, endedNoteID)
	}
	if len(queueStub.delays) != 1 || queueStub.delays[0] <= 0 || queueStub.delays[0] > time.Hour {
		t.Fatalf("the wait of the telling holds %v, want the wait until the question ends", queueStub.delays)
	}
}

func TestRemoteAccountsRegisterTheirInstance(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	store := &SQLPersonStore{Pool: pool}
	person := func(name string) PersonDocument {
		return PersonDocument{
			Account: RemoteAccount{Username: name, UsernameLower: name, Host: "remote.example", URI: "https://remote.example/users/" + name, Inbox: "https://remote.example/inbox", Tags: []string{}, Emojis: []string{}},
			Profile: PersonProfile{FollowingVisibility: "public", FollowersVisibility: "public"},
		}
	}
	for _, name := range []string{"alice", "bob"} {
		if err := store.InsertPerson(ctx, person(name)); err != nil {
			t.Fatalf("insert %s: %v", name, err)
		}
	}
	var count int
	if err := pool.QueryRow(ctx, sqlFixtureapstoredbtesttestTestRemoteAccountsRegisterTheirInstance01, "remote.example").Scan(&count); err != nil {
		t.Fatalf("instance was not registered: %v", err)
	}
	if count != 2 {
		t.Fatalf("instance has %d users, want 2", count)
	}
	if err := store.InsertPerson(ctx, person("alice")); err == nil {
		t.Fatal("duplicate account succeeded")
	}
	if err := pool.QueryRow(ctx, sqlFixtureapstoredbtesttestTestRemoteAccountsRegisterTheirInstance02, "remote.example").Scan(&count); err != nil || count != 2 {
		t.Fatalf("duplicate changed count to %d: %v", count, err)
	}
}

func TestRemoteInstanceMigrationRestoresExistingAccounts(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	store := &SQLPersonStore{Pool: pool}
	for _, name := range []string{"alice", "bob"} {
		person := PersonDocument{
			Account: RemoteAccount{Username: name, UsernameLower: name, Host: "old.example", URI: "https://old.example/users/" + name, Inbox: "https://old.example/inbox", Tags: []string{}, Emojis: []string{}},
			Profile: PersonProfile{FollowingVisibility: "public", FollowersVisibility: "public"},
		}
		if err := store.InsertPerson(ctx, person); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, sqlFixtureapstoredbtesttestTestRemoteInstanceMigrationRestoresExistingAccounts01); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, sqlFixtureapstoredbtesttestTestRemoteInstanceMigrationRestoresExistingAccounts02); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("testdata/migrations/0035_repair_remote_instances.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	var count, followers int
	if err := pool.QueryRow(ctx, sqlFixtureapstoredbtesttestTestRemoteInstanceMigrationRestoresExistingAccounts03).Scan(&count, &followers); err != nil || count != 2 || followers != 1 {
		t.Fatalf("migration restored %d users and %d local followers: %v", count, followers, err)
	}
	if _, err := pool.Exec(ctx, sqlFixtureapstoredbtesttestTestRemoteInstanceMigrationRestoresExistingAccounts04); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	var note string
	if err := pool.QueryRow(ctx, sqlFixtureapstoredbtesttestTestRemoteInstanceMigrationRestoresExistingAccounts05).Scan(&note); err != nil || note != "preserve" {
		t.Fatalf("migration changed moderation note %q: %v", note, err)
	}
}

// TestTheFeaturedNotesOfAnAccountReplaceThePins checks that the notes of the
// featured collection of an account take the place of the ones the account
// held, and that the order of the collection is the order in which the
// readers of the pins of the account read them back.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:703
func TestTheFeaturedNotesOfAnAccountReplaceThePins(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	store := &SQLPersonStore{Pool: pool}
	document := PersonDocument{
		Account: RemoteAccount{Username: "featured", UsernameLower: "featured", Host: "remote.example", URI: "https://remote.example/users/featured", Inbox: "https://remote.example/inbox", Tags: []string{}, Emojis: []string{}},
		Profile: PersonProfile{FollowingVisibility: "public", FollowersVisibility: "public"},
	}
	if err := store.InsertPerson(ctx, document); err != nil {
		t.Fatalf("insert the account: %v", err)
	}
	account, err := store.FindPersonByURI(ctx, document.Account.URI)
	if err != nil {
		t.Fatalf("read the account: %v", err)
	}

	for _, noteID := range []string{"note-a", "note-b", "note-c"} {
		if _, err := pool.Exec(ctx, sqlFixtureapstoredbtesttestTestTheFeaturedNotesOfAnAccountReplaceThePins01,
			noteID, account.ID); err != nil {
			t.Fatalf("write the note %s: %v", noteID, err)
		}
	}

	if err := store.UpdatePersonFeatured(ctx, account.ID, []string{"note-a", "note-b", "note-c"}); err != nil {
		t.Fatalf("write the pins of the account: %v", err)
	}

	// The first call held the pins of an earlier reading down, so the pins
	// of the second reading are the only ones the account holds.
	if err := store.UpdatePersonFeatured(ctx, account.ID, []string{"note-c", "note-b"}); err != nil {
		t.Fatalf("write the pins of the account again: %v", err)
	}

	ids, err := sqlc.New(pool).UserPinnedNoteIDs(ctx, account.ID)
	if err != nil {
		t.Fatalf("read the pins of the account: %v", err)
	}
	if len(ids) != 2 {
		t.Fatalf("the account holds %d pins, want 2", len(ids))
	}

	// The readers of the pins read them from the latest identifier back, so
	// the first note of the collection is the first one they read.
	want := []string{"note-c", "note-b"}
	for i, id := range ids {
		if id != want[i] {
			t.Errorf("the pin %d holds the note %s, want %s", i, id, want[i])
		}
	}
}

// TestTheHealthOfAnInstanceIsWrittenByTheDeliveries checks that a delivery
// that failed marks the instance of it as one that does not answer, that a
// delivery that was answered takes the mark out, and that an instance that
// has not answered for seven days is suspended for the instance.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts:110
func TestTheHealthOfAnInstanceIsWrittenByTheDeliveries(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	policy := &SQLDeliveryPolicy{Pool: pool, Queries: sqlc.New(pool)}

	host := "silent.example"

	// The first failure marks the instance, and it registers the instance
	// the instance held no row of yet.
	if err := policy.DeliveryFailed(ctx, host); err != nil {
		t.Fatalf("write the failure of the delivery down: %v", err)
	}
	var notResponding bool
	if err := pool.QueryRow(ctx, sqlFixtureapstoredbtesttestTestTheHealthOfAnInstanceIsWrittenByTheDeliveries01, host).Scan(&notResponding); err != nil {
		t.Fatalf("read the instance: %v", err)
	}
	if !notResponding {
		t.Fatal("the instance that failed is not marked as one that does not answer")
	}
	var since *time.Time
	if err := pool.QueryRow(ctx, sqlFixtureapstoredbtesttestTestTheHealthOfAnInstanceIsWrittenByTheDeliveries02, host).Scan(&since); err != nil {
		t.Fatalf("read the moment of the silence of the instance: %v", err)
	}
	if since == nil {
		t.Fatal("the row of the instance holds no moment of the silence")
	}

	// The answer of the instance takes the mark out of it.
	if err := policy.DeliveryAnswered(ctx, host); err != nil {
		t.Fatalf("write the answer of the delivery down: %v", err)
	}
	if err := pool.QueryRow(ctx, sqlFixtureapstoredbtesttestTestTheHealthOfAnInstanceIsWrittenByTheDeliveries03, host).Scan(&notResponding); err != nil {
		t.Fatalf("read the instance: %v", err)
	}
	if notResponding {
		t.Fatal("the instance that answered holds the mark of one that does not answer")
	}

	// The instance that is away for more than seven days is suspended for
	// the instance, and the deliveries of the instance wait for it no more.
	if _, err := pool.Exec(ctx, sqlFixtureapstoredbtesttestTestTheHealthOfAnInstanceIsWrittenByTheDeliveries04, host); err != nil {
		t.Fatalf("make the instance away for a week: %v", err)
	}
	if err := policy.DeliveryFailed(ctx, host); err != nil {
		t.Fatalf("write the failure of the delivery down again: %v", err)
	}
	var state string
	if err := pool.QueryRow(ctx, sqlFixtureapstoredbtesttestTestTheHealthOfAnInstanceIsWrittenByTheDeliveries05, host).Scan(&state); err != nil {
		t.Fatalf("read the instance: %v", err)
	}
	if state != "autoSuspendedForNotResponding" {
		t.Fatalf("the instance that is away for a week holds the state %s", state)
	}
}

// TestTheReceiptOfAnActivityIsWrittenDown checks that an activity that the
// instance received writes the health of the instance that sent it down: the
// moment of the receipt lands in the row of the instance, the mark of the
// instance that does not answer is taken out of it, and an instance that was
// suspended for its silence speaks again. The chart of the instances of the
// federation holds the request of the instance too.
//
// Source: packages/backend/src/queue/processors/InboxProcessorService.ts:232
func TestTheReceiptOfAnActivityIsWrittenDown(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	policy := &SQLDeliveryPolicy{Pool: pool, Queries: sqlc.New(pool)}

	host := "speaking.example"

	// The instance that is away for more than seven days is suspended for
	// the instance, because an instance that is away for a week is an
	// instance that the deliveries of this one wait for in vain.
	if err := policy.DeliveryFailed(ctx, host); err != nil {
		t.Fatalf("write the failure of the delivery down: %v", err)
	}
	if _, err := pool.Exec(ctx, sqlFixtureapstoredbtesttestTestTheReceiptOfAnActivityIsWrittenDown01, host); err != nil {
		t.Fatalf("make the instance away for a week: %v", err)
	}
	if err := policy.DeliveryFailed(ctx, host); err != nil {
		t.Fatalf("suspend the instance that is away for a week: %v", err)
	}

	// The activity of the instance that speaks again takes the suspension
	// and the mark of the silence out of the row of it, and the moment of
	// the receipt is written into the row.
	if err := policy.InboxAnswered(ctx, host); err != nil {
		t.Fatalf("write the receipt of the activity down: %v", err)
	}
	var state string
	var notResponding bool
	var received *time.Time
	if err := pool.QueryRow(ctx, sqlFixtureapstoredbtesttestTestTheReceiptOfAnActivityIsWrittenDown02, host).Scan(&state, &notResponding, &received); err != nil {
		t.Fatalf("read the instance: %v", err)
	}
	if state != "none" {
		t.Fatalf("the instance that speaks again holds the state %s", state)
	}
	if notResponding {
		t.Fatal("the instance that speaks again holds the mark of one that does not answer")
	}
	if received == nil {
		t.Fatal("the row of the instance holds no moment of the receipt")
	}

	// The chart of the instances of the federation holds the request of the
	// instance, and the chart of the requests of an instance holds one row
	// for the instance.
	group := host
	series, err := chart.NewCounter(pool, chart.Instance).Get(ctx, chart.SpanHour, 1, nil, &group)
	if err != nil {
		t.Fatalf("read the chart of the instance: %v", err)
	}
	requests, ok := series["requests"].(map[string]any)
	if !ok {
		t.Fatal("the chart of the instance holds no counters of the requests")
	}
	counts, ok := requests["received"].([]int)
	if !ok || len(counts) == 0 || counts[len(counts)-1] != 1 {
		t.Fatalf("the chart of the instance holds %v, want the one request received", requests["received"])
	}
}

// TestTheChartsOfTheFederationHoldTheTraffic checks that the chart of the
// federation holds the instances that were delivered to, the ones that the
// requests stalled on and the ones that the activities came from.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts:87,
// packages/backend/src/queue/processors/InboxProcessorService.ts:229
func TestTheChartsOfTheFederationHoldTheTraffic(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	SetChartPool(pool)
	defer SetChartPool(nil)

	host := "chart.example"

	if err := chart.NewCounter(pool, chart.Federation).Commit(ctx, chart.Commit{}, nil); err != nil {
		t.Fatalf("make the row of the chart: %v", err)
	}
	commitFederationDelivered(ctx, host, true)
	commitFederationDelivered(ctx, host, false)
	commitFederationInbox(ctx, host)

	var delivered int
	var stalled int
	var inbox int
	if err := pool.QueryRow(ctx, sqlFixtureapstoredbtesttestTestTheChartsOfTheFederationHoldTheTraffic01).Scan(&delivered, &stalled, &inbox); err != nil {
		t.Fatalf("read the chart of the federation: %v", err)
	}
	if delivered != 1 || stalled != 1 || inbox != 1 {
		t.Fatalf("the chart of the federation holds %d delivered, %d stalled, %d inbox, want one of each", delivered, stalled, inbox)
	}

	var deliveredHosts []string
	if err := pool.QueryRow(ctx, sqlFixtureapstoredbtesttestTestTheChartsOfTheFederationHoldTheTraffic02).Scan(&deliveredHosts); err != nil {
		t.Fatalf("read the instances of the chart: %v", err)
	}
	if len(deliveredHosts) != 1 || deliveredHosts[0] != host {
		t.Fatalf("the chart of the federation holds the instances %v, want %v", deliveredHosts, []string{host})
	}
}

// rewriteHostClient sends the requests of the metadata of an instance to the
// server of the test, which holds the pages of the other instance on the
// loopback network, while the reader of the metadata asks for the pages at
// the address of the host of the instance itself.
type rewriteHostClient struct {
	// server is the address that the requests go to.
	server string
}

// Do sends the request and returns the answer of it.
func (c rewriteHostClient) Do(ctx context.Context, req *http.Request) (*http.Response, error) {
	if path, ok := strings.CutPrefix(req.URL.String(), "https://test.instance"); ok {
		rewritten, err := url.Parse(c.server + path)
		if err != nil {
			return nil, err
		}
		req.URL = rewritten
	}
	return http.DefaultClient.Do(req.WithContext(ctx))
}

// TestTheMetadataOfAnInstanceIsReadAnew checks that the reader of the
// metadata of an instance writes the readings of the nodeinfo, the page and
// the manifest of the instance into the row of it: the name of the software
// and the counts of the accounts of it, the one that keeps it, the name and
// the description and the color of the theme of the page of it, and the
// pictures of it. The manifest of the instance of the test holds nothing,
// and the reader answers with the pictures that the page of it names.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts
func TestTheMetadataOfAnInstanceIsReadAnew(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/nodeinfo":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"links":[{"rel":"` + nodeinfoRelation1_0 + `","href":"https://test.instance/nodeinfo/1.0"},{"rel":"` + nodeinfoRelation2_0 + `","href":"https://test.instance/nodeinfo/2.0"}]}`))
		case "/nodeinfo/2.0":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"software":{"name":"MiTest","version":"1.2.3"},"openRegistrations":true,"metadata":{"maintainer":{"name":"Ada","email":"ada@test.instance"}}}`))
		case "/":
			_, _ = w.Write([]byte(`<html><head>
				<meta property="og:title" content="Test Instance">
				<meta name="description" content="A test instance">
				<meta name="theme-color" content="rgb(0, 170, 85)">
				<link rel="apple-touch-icon" href="/apple.png">
				<link rel="icon" href="/favicon-big.png">
			</head><body></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	service := federatedinstance.NewService(pool, sqlc.New(pool))
	instance, err := service.FetchOrRegister(ctx, "test.instance")
	if err != nil {
		t.Fatalf("record the instance: %v", err)
	}

	reader := &SQLInstanceMetadata{
		Pool:    pool,
		Queries: sqlc.New(pool),
		Client:  rewriteHostClient{server: server.URL},
	}
	reader.refresh(ctx, instance)

	read, err := service.Fetch(ctx, instance.Host)
	if err != nil || read == nil {
		t.Fatalf("read the instance anew: %v", err)
	}
	if read.SoftwareName == nil || *read.SoftwareName != "mitest" {
		t.Fatalf("the name of the software is %v, want mitest", read.SoftwareName)
	}
	if read.SoftwareVersion == nil || *read.SoftwareVersion != "1.2.3" {
		t.Fatalf("the version of the software is %v, want 1.2.3", read.SoftwareVersion)
	}
	if read.OpenRegistrations == nil || !*read.OpenRegistrations {
		t.Fatalf("the registrations of the instance are %v, want open", read.OpenRegistrations)
	}
	if read.MaintainerName == nil || *read.MaintainerName != "Ada" {
		t.Fatalf("the one that keeps the instance is %v, want Ada", read.MaintainerName)
	}
	if read.MaintainerEmail == nil || *read.MaintainerEmail != "ada@test.instance" {
		t.Fatalf("the address of the mail of the keeper is %v, want ada@test.instance", read.MaintainerEmail)
	}
	if read.Name == nil || *read.Name != "Test Instance" {
		t.Fatalf("the name of the instance is %v, want Test Instance", read.Name)
	}
	if read.Description == nil || *read.Description != "A test instance" {
		t.Fatalf("the description of the instance is %v, want A test instance", read.Description)
	}
	if read.ThemeColor == nil || *read.ThemeColor != "#00aa55" {
		t.Fatalf("the color of the theme of the instance is %v, want #00aa55", read.ThemeColor)
	}
	if read.IconURL == nil || *read.IconURL != "https://test.instance/apple.png" {
		t.Fatalf("the picture of the instance is %v, want https://test.instance/apple.png", read.IconURL)
	}
	if read.FaviconURL == nil || *read.FaviconURL != "https://test.instance/favicon-big.png" {
		t.Fatalf("the small picture of the instance is %v, want https://test.instance/favicon-big.png", read.FaviconURL)
	}
	if read.InfoUpdatedAt == nil {
		t.Fatal("the moment of the reading of the metadata was not written")
	}
}

// TestRemoteAccountRefreshKeepsTheCreateOnlyFields checks that the reading
// anew of the account of another instance leaves the fields that the
// instance only reads when the account arrives as they are, even when the
// document of the account that is read anew holds nothing for them.
//
// The upstream backend writes the telling that the contents of the account
// are only for the accounts that signed in, and the moments before which
// the notes of the account are hidden or only for the accounts that follow
// it, when the account is created, and it does not read them again.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func TestRemoteAccountRefreshKeepsTheCreateOnlyFields(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	store := &SQLPersonStore{Pool: pool}

	hidden := int32(-3600)
	followersOnly := int32(1800)
	created := PersonDocument{
		Account: RemoteAccount{
			Username: "carol", UsernameLower: "carol", Host: "remote.example",
			URI:   "https://remote.example/users/carol",
			Inbox: "https://remote.example/users/carol/inbox",
			Tags:  []string{}, Emojis: []string{},
			RequireSigninToViewContents:  true,
			MakeNotesHiddenBefore:        &hidden,
			MakeNotesFollowersOnlyBefore: &followersOnly,
		},
		Profile: PersonProfile{FollowingVisibility: "public", FollowersVisibility: "public"},
	}
	if err := store.InsertPerson(ctx, created); err != nil {
		t.Fatalf("write the account: %v", err)
	}

	kept, err := store.FindPersonByURI(ctx, created.Account.URI)
	if err != nil || kept == nil {
		t.Fatalf("read the account: %v", err)
	}
	if !kept.RequireSigninToViewContents || kept.MakeNotesHiddenBefore == nil || *kept.MakeNotesHiddenBefore != hidden {
		t.Fatalf("the account was created without the fields it only hands over once: %v", kept)
	}

	// The document that is read anew holds nothing for the fields, the way
	// the reading of a document of an account that does not name them
	// answers, and the account keeps what it held when it arrived.
	if err := store.UpdatePerson(ctx, PersonDocument{
		Account: RemoteAccount{
			ID:       kept.ID,
			Username: "carol", UsernameLower: "carol", Host: "remote.example",
			URI:   "https://remote.example/users/carol",
			Inbox: "https://remote.example/users/carol/inbox",
			Tags:  []string{}, Emojis: []string{},
		},
		Profile: PersonProfile{FollowingVisibility: "public", FollowersVisibility: "public"},
	}); err != nil {
		t.Fatalf("write the changes of the account: %v", err)
	}

	refreshed, err := store.FindPersonByID(ctx, kept.ID)
	if err != nil || refreshed == nil {
		t.Fatalf("read the account anew: %v", err)
	}
	if !refreshed.RequireSigninToViewContents {
		t.Error("the telling that the contents are only for the accounts that signed in was wiped")
	}
	if refreshed.MakeNotesHiddenBefore == nil || *refreshed.MakeNotesHiddenBefore != hidden {
		t.Errorf("the moment before which the notes are hidden holds %v, want %d", refreshed.MakeNotesHiddenBefore, hidden)
	}
	if refreshed.MakeNotesFollowersOnlyBefore == nil || *refreshed.MakeNotesFollowersOnlyBefore != followersOnly {
		t.Errorf("the moment before which the notes are for the followers holds %v, want %d", refreshed.MakeNotesFollowersOnlyBefore, followersOnly)
	}
}

// TestRemoteAccountRefreshKeepsThePictureItCannotRead checks that the
// reading anew of the account of another instance keeps the picture the
// account held when the field of the picture of the document names
// something the instance cannot read, and that it takes the picture away
// when the document names none.
//
// The upstream backend keeps the picture the account held when the reading
// of the picture of the document fails, and it takes the picture away only
// when the field of the document names no picture at all.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:258
func TestRemoteAccountRefreshKeepsThePictureItCannotRead(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	store := &SQLPersonStore{Pool: pool}
	service := &PersonService{Accounts: store, Resolver: &featuredTestResolver{documents: map[string]IObject{}}}

	picture := "https://remote.example/pictures/face.png"
	created := PersonDocument{
		Account: RemoteAccount{
			Username: "dave", UsernameLower: "dave", Host: "remote.example",
			URI:       "https://remote.example/users/dave",
			Inbox:     "https://remote.example/users/dave/inbox",
			AvatarURL: &picture,
			Tags:      []string{}, Emojis: []string{},
		},
		Profile: PersonProfile{FollowingVisibility: "public", FollowersVisibility: "public"},
	}
	if err := store.InsertPerson(ctx, created); err != nil {
		t.Fatalf("write the account: %v", err)
	}

	actor := func(fields IObject) IObject {
		document := IObject{
			"id":                "https://remote.example/users/dave",
			"type":              "Person",
			"inbox":             "https://remote.example/users/dave/inbox",
			"preferredUsername": "dave",
		}
		for name, value := range fields {
			document[name] = value
		}
		return document
	}

	// The field that names a picture the instance cannot read answers
	// nothing, and the account keeps the picture it held.
	if _, err := service.UpdatePerson(ctx, "https://remote.example/users/dave", nil, actor(IObject{
		"icon": "a text that is no picture",
	})); err != nil {
		t.Fatalf("read the account anew: %v", err)
	}
	kept, err := store.FindPersonByURI(ctx, "https://remote.example/users/dave")
	if err != nil || kept == nil {
		t.Fatalf("read the account: %v", err)
	}
	if kept.AvatarURL == nil || *kept.AvatarURL != picture {
		t.Errorf("the account lost the picture it held: %v", kept.AvatarURL)
	}

	// The field that names no picture at all takes the picture the account
	// held away.
	if _, err := service.UpdatePerson(ctx, "https://remote.example/users/dave", nil, actor(nil)); err != nil {
		t.Fatalf("read the account anew: %v", err)
	}
	removed, err := store.FindPersonByURI(ctx, "https://remote.example/users/dave")
	if err != nil || removed == nil {
		t.Fatalf("read the account anew: %v", err)
	}
	if removed.AvatarURL != nil {
		t.Errorf("the account held the picture %v after the document took it away", *removed.AvatarURL)
	}
}

// TestTheEmojisHoldTheIdentifierTheWayTheWritingNamesIt checks that the
// rows of the emojis of another instance hold the identifier of it the way
// the writing of the document of it names it.
//
// The upstream backend writes the identifier of the document into the row
// it writes, and the repository of it holds the columns the writing names
// and leaves the ones it does not name alone: a document that names no
// identifier writes a row that holds none, and a change of an emoji whose
// document names no identifier leaves the identifier the row already
// holds alone, and a document that names the nothing that is there lets
// the row hold nothing.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts:405
func TestTheEmojisHoldTheIdentifierTheWayTheWritingNamesIt(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	store := &SQLNoteStore{Pool: pool, Config: nil}

	host := "emojiid.example"

	uriOf := func(name string) *string {
		var uri *string
		if err := pool.QueryRow(ctx, sqlFixtureapstoredbtesttestTestTheEmojisHoldTheIdentifierTheWayTheWritingNamesIt01, host, name).Scan(&uri); err != nil {
			t.Fatalf("read the identifier of the emoji %s: %v", name, err)
		}
		return uri
	}

	write := func(name string, uri *string, named bool, url string) {
		if err := store.UpdateEmoji(ctx, host, RemoteEmoji{
			Name:        name,
			URI:         uri,
			URINamed:    named,
			OriginalURL: url,
			PublicURL:   url,
		}); err != nil {
			t.Fatalf("write the emoji %s: %v", name, err)
		}
	}

	insert := func(name string, uri *string, named bool) {
		if err := store.InsertEmoji(ctx, host, RemoteEmoji{
			Name:        name,
			URI:         uri,
			URINamed:    named,
			OriginalURL: "https://emojiid.example/files/" + name + ".png",
			PublicURL:   "https://emojiid.example/files/" + name + ".png",
		}); err != nil {
			t.Fatalf("write the emoji %s: %v", name, err)
		}
	}

	// A document that names no identifier writes a row that holds none.
	insert("unnamed", nil, false)
	if uri := uriOf("unnamed"); uri != nil {
		t.Errorf("the emoji the document names no identifier for holds %v, want none", *uri)
	}

	// A document that names the nothing that is there writes a row that
	// holds none.
	insert("null", nil, true)
	if uri := uriOf("null"); uri != nil {
		t.Errorf("the emoji the document names the nothing for holds %v, want none", *uri)
	}

	// A document that names an identifier that is empty writes it.
	insert("empty", pointerOf(""), false)
	if uri := uriOf("empty"); uri == nil || *uri != "" {
		t.Errorf("the emoji the document names the empty identifier for holds %v, want empty", uri)
	}

	// A document that names an identifier writes it.
	insert("named", pointerOf("https://emojiid.example/emojis/shipit"), true)
	if uri := uriOf("named"); uri == nil || *uri != "https://emojiid.example/emojis/shipit" {
		t.Errorf("the emoji the document names an identifier for holds %v, want the identifier", uri)
	}

	// The change of an emoji whose document names no identifier leaves the
	// identifier the row holds alone, and it changes the picture of it.
	write("named", nil, false, "https://emojiid.example/files/named2.png")
	if uri := uriOf("named"); uri == nil || *uri != "https://emojiid.example/emojis/shipit" {
		t.Errorf("the emoji held %v after the change that names no identifier, want the identifier it held", uri)
	}
	var url string
	if err := pool.QueryRow(ctx, sqlFixtureapstoredbtesttestTestTheEmojisHoldTheIdentifierTheWayTheWritingNamesIt02, host, "named").Scan(&url); err != nil {
		t.Fatalf("read the picture of the emoji: %v", err)
	}
	if url != "https://emojiid.example/files/named2.png" {
		t.Errorf("the emoji held the picture %q after the change, want the new one", url)
	}

	// The change of an emoji whose document names the nothing that is
	// there lets the row hold nothing.
	write("named", nil, true, "https://emojiid.example/files/named3.png")
	if uri := uriOf("named"); uri != nil {
		t.Errorf("the emoji held %v after the change that names the nothing, want none", *uri)
	}

	// The change of an emoji whose document names an identifier writes it.
	write("named", pointerOf("https://emojiid.example/emojis/new"), true, "https://emojiid.example/files/named4.png")
	if uri := uriOf("named"); uri == nil || *uri != "https://emojiid.example/emojis/new" {
		t.Errorf("the emoji held %v after the change that names an identifier, want the new one", uri)
	}

	// The change of the row that holds nothing, whose document names no
	// identifier, holds nothing still.
	write("unnamed", nil, false, "https://emojiid.example/files/unnamed2.png")
	if uri := uriOf("unnamed"); uri != nil {
		t.Errorf("the row that held nothing holds %v after the change that names no identifier, want none", *uri)
	}
}
