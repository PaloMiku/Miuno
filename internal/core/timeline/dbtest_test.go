//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package timeline_test

import (
	"context"
	_ "embed"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/timeline"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/dbtest_test/anAccount-01.sql
var sqlFixturedbtesttestanAccount01 string

//go:embed testdata/sql/dbtest_test/aRemoteNote-01.sql
var sqlFixturedbtesttestaRemoteNote01 string

//go:embed testdata/sql/dbtest_test/aFollowing-01.sql
var sqlFixturedbtesttestaFollowing01 string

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

// aLocalNote writes a public note of the account down through the service
// that writes the notes of the instance.
func aLocalNote(t *testing.T, ctx context.Context, pool *db.Pool, author *sqlc.User, text string) *sqlc.Note {
	t.Helper()

	written, err := note.NewService(pool, sqlc.New(pool), &config.Config{}).Create(ctx, author, note.CreateOptions{Text: &text})
	if err != nil {
		t.Fatalf("write the note of %s: %v", author.Username, err)
	}
	return written
}

// aRemoteNote writes a note of another instance down, the way the inbox
// stores the notes that reach the instance from it.
func aRemoteNote(t *testing.T, ctx context.Context, pool *db.Pool, author *sqlc.User, text, visibility string) *sqlc.Note {
	t.Helper()

	id := mid.AID(time.Now())
	uri := "https://" + *author.Host + "/notes/" + id
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestaRemoteNote01,
		id, author.ID, visibility, text, uri, *author.Host); err != nil {
		t.Fatalf("write the note of the other instance: %v", err)
	}

	written, err := sqlc.New(pool).NoteOfID(ctx, id)
	if err != nil {
		t.Fatalf("read the note of the other instance: %v", err)
	}
	return &written
}

// aFollowing writes that the follower follows the followee down.
func aFollowing(t *testing.T, ctx context.Context, pool *db.Pool, follower, followee *sqlc.User) {
	t.Helper()

	if _, err := pool.Exec(ctx, sqlFixturedbtesttestaFollowing01, mid.AID(time.Now()), followee.ID, follower.ID); err != nil {
		t.Fatalf("write the following: %v", err)
	}
}

// TestTheLocalTimelineOfAnAccountHoldsTheNotesOfTheInstanceOnly checks that
// the local timeline of an account holds the public notes of this instance
// only: the notes of the other instances belong to the global timeline.
func TestTheLocalTimelineOfAnAccountHoldsTheNotesOfTheInstanceOnly(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice", "")
	carol := anAccount(t, ctx, pool, "carol", "remote.example")

	local := aLocalNote(t, ctx, pool, alice, "a note of this instance")
	remote := aRemoteNote(t, ctx, pool, carol, "a note of the other instance", "public")

	rows, err := timeline.NewService(pool, sqlc.New(pool), &config.Config{}).Local(ctx, alice, timeline.Options{Limit: 10})
	if err != nil {
		t.Fatalf("read the local timeline: %v", err)
	}

	ids := map[string]bool{}
	for _, row := range rows {
		ids[row.ID] = true
	}
	if !ids[local.ID] {
		t.Fatal("the local timeline lost the note of this instance")
	}
	if ids[remote.ID] {
		t.Fatal("the local timeline holds the note of the other instance")
	}
}

// TestTheHybridTimelineOfAnAccountHoldsThePublicNotesOfTheInstanceAndTheOnesOfItsFollowees
// checks that the hybrid timeline of an account holds the public notes of
// this instance and the notes of the accounts it follows, and that the
// public notes of the accounts it does not follow stay out of it.
func TestTheHybridTimelineOfAnAccountHoldsThePublicNotesOfTheInstanceAndTheOnesOfItsFollowees(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice", "")
	carol := anAccount(t, ctx, pool, "carol", "remote.example")
	dave := anAccount(t, ctx, pool, "dave", "remote.example")

	aFollowing(t, ctx, pool, alice, carol)

	local := aLocalNote(t, ctx, pool, alice, "a note of this instance")
	followees := aRemoteNote(t, ctx, pool, carol, "a note of the account the caller follows", "home")
	stranger := aRemoteNote(t, ctx, pool, dave, "a note of an account the caller does not follow", "public")

	rows, err := timeline.NewService(pool, sqlc.New(pool), &config.Config{}).Hybrid(ctx, alice, timeline.Options{Limit: 10})
	if err != nil {
		t.Fatalf("read the hybrid timeline: %v", err)
	}

	ids := map[string]bool{}
	for _, row := range rows {
		ids[row.ID] = true
	}
	if !ids[local.ID] {
		t.Fatal("the hybrid timeline lost the note of this instance")
	}
	if !ids[followees.ID] {
		t.Fatal("the hybrid timeline lost the note of the account the caller follows")
	}
	if ids[stranger.ID] {
		t.Fatal("the hybrid timeline holds the public note of an account the caller does not follow")
	}
}

// TestTheLocalTimelineReadsTheSameNotesInBothDirections checks that the page
// read forward holds the notes of the page read backward, in the other order.
//
// The direction is not a parameter of one query: the port keeps two statements
// whose ORDER BY names the column, so that PostgreSQL can use an index instead
// of sorting every matching row. Two statements are two places a filter can
// drift, and a page that loses or repeats a note is what a drift looks like.
func TestTheLocalTimelineReadsTheSameNotesInBothDirections(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	alice := anAccount(t, ctx, pool, "alice", "")

	written := make([]string, 0, 3)
	for _, text := range []string{"the first", "the second", "the third"} {
		written = append(written, aLocalNote(t, ctx, pool, alice, text).ID)
	}

	service := timeline.NewService(pool, sqlc.New(pool), &config.Config{})

	backward, err := service.Local(ctx, alice, timeline.Options{Limit: 10})
	if err != nil {
		t.Fatalf("read the local timeline backward: %v", err)
	}
	forward, err := service.Local(ctx, alice, timeline.Options{Limit: 10, Order: "ASC"})
	if err != nil {
		t.Fatalf("read the local timeline forward: %v", err)
	}

	if len(backward) != len(written) || len(forward) != len(written) {
		t.Fatalf("the timeline holds %d and %d notes, want %d", len(backward), len(forward), len(written))
	}
	for i := range written {
		if backward[i].ID != written[len(written)-1-i] {
			t.Fatalf("the note %d of the backward page is %s, want %s", i, backward[i].ID, written[len(written)-1-i])
		}
		if forward[i].ID != written[i] {
			t.Fatalf("the note %d of the forward page is %s, want %s", i, forward[i].ID, written[i])
		}
	}
}

// statementTracer keeps the last statement of a timeline that orders by the
// identifier of the note, with the arguments it was given.
//
// The plan of the timeline is the plan of that statement, and the statement
// is written by the compiler of the queries rather than by this test: a test
// that explained a copy of the query would explain a query the port does not
// send.
type statementTracer struct {
	sql  string
	args []any
}

func (t *statementTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.Contains(data.SQL, "ORDER BY note.id DESC") {
		t.sql = data.SQL
		t.args = data.Args
	}
	return ctx
}

// TraceQueryEnd is the other half of the interface of a tracer, and this
// tracer keeps nothing of an end.
func (t *statementTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// TestThePlanOfTheLocalTimeline explains the local timeline over a volume of
// notes, so that the plan of it is read where the query is slow.
//
// The query orders by the identifier of the note rather than by a CASE over
// the direction, because PostgreSQL cannot use an index for a CASE: over the
// notes of this test the plan of the CASE was a sequential scan of every
// public note of the instance and a sort of the whole of them, which spilled
// to disk. The plan is read with the generic plan forced, because that is the
// plan a process that has run the query many times settles on.
//
// The test is skipped unless MIUNO_EXPLAIN is set, because it writes two
// hundred thousand rows.
func TestThePlanOfTheLocalTimeline(t *testing.T) {
	if os.Getenv("MIUNO_EXPLAIN") == "" {
		t.Skip("set MIUNO_EXPLAIN to explain the plan of the local timeline")
	}

	ctx := context.Background()
	dbtest.Pool(t)
	url := dbtest.URL(t)

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("read the address of the database: %v", err)
	}
	tracer := &statementTracer{}
	cfg.ConnConfig.Tracer = tracer

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open the traced pool: %v", err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, planFixtureSQL); err != nil {
		t.Fatalf("write the notes of the plan: %v", err)
	}

	queries := sqlc.New(pool)
	viewer, err := queries.UserOfID(ctx, "u0000000001")
	if err != nil {
		t.Fatalf("read the viewer: %v", err)
	}

	timelines := timeline.NewService(pool, queries, &config.Config{})
	if _, err := timelines.Local(ctx, &viewer, timeline.Options{Limit: 10}); err != nil {
		t.Fatalf("read the local timeline: %v", err)
	}
	if tracer.sql == "" {
		t.Fatal("the timeline sent no statement that orders by the note")
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire a connection: %v", err)
	}
	defer conn.Release()

	// The generic plan is the one a statement that is run again and again
	// settles on, and the planner no longer knows the value of the direction
	// when it makes it.
	if _, err := conn.Exec(ctx, "SET plan_cache_mode = force_generic_plan"); err != nil {
		t.Fatalf("ask for the generic plan: %v", err)
	}

	rows, err := conn.Query(ctx, "EXPLAIN (ANALYZE, COSTS OFF) "+tracer.sql, tracer.args...)
	if err != nil {
		t.Fatalf("explain the timeline: %v", err)
	}
	defer rows.Close()

	plan := make([]string, 0, 32)
	for rows.Next() {
		line := ""
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("read the plan: %v", err)
		}
		t.Log(line)
		plan = append(plan, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the plan: %v", err)
	}

	for _, line := range plan {
		if strings.Contains(line, "Sort") {
			t.Fatalf("the plan sorts the notes instead of reading the index:\n%s", strings.Join(plan, "\n"))
		}
	}
}

// planFixtureSQL writes the notes the plan of the local timeline is read over:
// two thousand accounts and two hundred thousand notes, of which three in ten
// are of this instance and one in ten belongs to a channel.
const planFixtureSQL = `
INSERT INTO "user" (id, username, "usernameLower")
SELECT 'u' || lpad(g::text, 10, '0'), 'user' || g, 'user' || g
FROM generate_series(1, 2000) AS g;

INSERT INTO channel (id, name) VALUES ('c1', 'channel one');

INSERT INTO note (id, "userId", text, visibility, "userHost", "channelId")
SELECT 'n' || lpad(g::text, 12, '0'),
       'u' || lpad((1 + g % 2000)::text, 10, '0'),
       'note ' || g,
       'public',
       CASE WHEN g % 10 < 3 THEN NULL ELSE 'remote.example' END,
       CASE WHEN g % 10 = 7 THEN 'c1' ELSE NULL END
FROM generate_series(1, 200000) AS g;

ANALYZE note;
ANALYZE "user";
`
