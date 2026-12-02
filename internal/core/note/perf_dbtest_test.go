//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package note_test

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/timeline"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/perf_dbtest_test/TestTheTimelineReadsItsNotesInBoundedQueries-01.sql
var sqlFixtureperfdbtesttestTestTheTimelineReadsItsNotesInBoundedQueries01 string

//go:embed testdata/sql/perf_dbtest_test/TestTheTimelineReadsItsNotesInBoundedQueries-02.sql
var sqlFixtureperfdbtesttestTestTheTimelineReadsItsNotesInBoundedQueries02 string

//go:embed testdata/sql/perf_dbtest_test/TestThePackingOfRemoteEmojisIsBatched-01.sql
var sqlFixtureperfdbtesttestTestThePackingOfRemoteEmojisIsBatched01 string

//go:embed testdata/sql/perf_dbtest_test/TestThePackingOfRemoteEmojisIsBatched-02.sql
var sqlFixtureperfdbtesttestTestThePackingOfRemoteEmojisIsBatched02 string

//go:embed testdata/sql/perf_dbtest_test/TestThePackingOfRemoteEmojisIsBatched-03.sql
var sqlFixtureperfdbtesttestTestThePackingOfRemoteEmojisIsBatched03 string

//go:embed testdata/sql/perf_dbtest_test/TestThePartialNotesOfAPageAreReadTogether-01.sql
var sqlFixtureperfdbtesttestTestThePartialNotesOfAPageAreReadTogether01 string

//go:embed testdata/sql/perf_dbtest_test/TestThePartialNotesOfAPageAreReadTogether-02.sql
var sqlFixtureperfdbtesttestTestThePartialNotesOfAPageAreReadTogether02 string

//go:embed testdata/sql/perf_dbtest_test/TestThePartialNotesOfAPageAreReadTogether-03.sql
var sqlFixtureperfdbtesttestTestThePartialNotesOfAPageAreReadTogether03 string

//go:embed testdata/sql/perf_dbtest_test/TestThePinnedNotesOfAProfileArePackedTogether-01.sql
var sqlFixtureperfdbtesttestTestThePinnedNotesOfAProfileArePackedTogether01 string

//go:embed testdata/sql/perf_dbtest_test/TestThePlanOfTheHomeTimeline-01.sql
var sqlFixtureperfdbtesttestTestThePlanOfTheHomeTimeline01 string

//go:embed testdata/sql/perf_dbtest_test/TestThePlanOfTheHomeTimeline-02.sql
var sqlFixtureperfdbtesttestTestThePlanOfTheHomeTimeline02 string

//go:embed testdata/sql/perf_dbtest_test/TestThePlanOfTheHomeTimeline-03.sql
var sqlFixtureperfdbtesttestTestThePlanOfTheHomeTimeline03 string

// queryTracer counts the queries of a pool by the name the compiler gave them.
type queryTracer struct {
	mu    sync.Mutex
	calls map[string]int
	total int

	// homeSQL and homeArgs hold the query and the parameters of the home
	// timeline, which the plan of the timeline is explained with.
	homeSQL  string
	homeArgs []any
}

//go:embed testdata/sql/perf_dbtest_test/analyze-timeline.sql
var analyzeTimelineSQL string

// TraceQueryStart counts the query that starts.
func (q *queryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	q.mu.Lock()
	defer q.mu.Unlock()
	name := queryName(data.SQL)
	q.total++
	q.calls[name]++
	if name == "TimelineHome" {
		q.homeSQL = data.SQL
		q.homeArgs = append([]any(nil), data.Args...)
	}
	return ctx
}

// TraceQueryEnd ends the count of the query.
func (q *queryTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// reset forgets the queries that were counted.
func (q *queryTracer) reset() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.calls = map[string]int{}
	q.total = 0
}

// snapshot answers the counts of the queries.
func (q *queryTracer) snapshot() (map[string]int, int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make(map[string]int, len(q.calls))
	for name, count := range q.calls {
		out[name] = count
	}
	return out, q.total
}

// queryName reads the name of a query out of its text.
func queryName(sql string) string {
	const marker = "-- name: "
	index := strings.Index(sql, marker)
	if index < 0 {
		return "other"
	}
	rest := sql[index+len(marker):]
	end := strings.IndexAny(rest, " \n")
	if end < 0 {
		return rest
	}
	return rest[:end]
}

// TestTheTimelineReadsItsNotesInBoundedQueries checks the number of the
// queries of a home timeline and of the packing of its notes.
//
// The number of the notes is the page of the timeline, and the number of the
// queries may not grow with the number of the authors of the page.
func TestTheTimelineReadsItsNotesInBoundedQueries(t *testing.T) {
	ctx := context.Background()
	dbtest.Pool(t)
	url := dbtest.URL(t)

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("read the address of the database: %v", err)
	}
	tracer := &queryTracer{calls: map[string]int{}}
	cfg.ConnConfig.Tracer = tracer

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open the traced pool: %v", err)
	}
	defer pool.Close()

	viewer := anAccount(t, ctx, pool, "viewer")

	const authors = 10
	now := time.Now()
	authorsOfThePage := make([]*sqlc.User, 0, authors)
	for i := 0; i < authors; i++ {
		author := anAccount(t, ctx, pool, fmt.Sprintf("author%02d", i))
		authorsOfThePage = append(authorsOfThePage, author)

		if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestTheTimelineReadsItsNotesInBoundedQueries01,
			mid.AID(now.Add(-time.Duration(authors-i)*time.Minute)), author.ID, viewer.ID); err != nil {
			t.Fatalf("follow the author %s: %v", author.Username, err)
		}

		if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestTheTimelineReadsItsNotesInBoundedQueries02,
			mid.AID(now.Add(-time.Duration(authors-i)*time.Second)), author.ID,
			fmt.Sprintf("note %d", i)); err != nil {
			t.Fatalf("write the note of %s: %v", author.Username, err)
		}
	}

	queries := sqlc.New(pool)
	notes := note.NewService(pool, queries, &config.Config{})
	timelines := timeline.NewService(pool, queries, &config.Config{})

	tracer.reset()
	start := time.Now()
	page, err := timelines.Home(ctx, viewer, timeline.Options{Limit: authors})
	homeElapsed := time.Since(start)
	if err != nil {
		t.Fatalf("read the timeline: %v", err)
	}
	homeCalls, homeTotal := tracer.snapshot()

	tracer.reset()
	start = time.Now()
	packed, err := notes.PackMany(ctx, page, viewer, note.PackOptions{Detail: true})
	packElapsed := time.Since(start)
	if err != nil {
		t.Fatalf("pack the timeline: %v", err)
	}
	packCalls, packTotal := tracer.snapshot()

	t.Logf("timeline: %d notes, %d queries, %s", len(page), homeTotal, homeElapsed)
	t.Logf("timeline queries: %s", formatCalls(homeCalls))
	t.Logf("packing: %d notes, %d queries, %s", len(packed), packTotal, packElapsed)
	t.Logf("packing queries: %s", formatCalls(packCalls))

	if len(page) != authors {
		t.Fatalf("the timeline holds %d notes, want %d", len(page), authors)
	}

	// The packing reads the authors in one query and packs them. A query per
	// author is the pattern this test bounds.
	if packTotal > 12 {
		t.Fatalf("the packing of %d notes sent %d queries, want a bounded number", len(packed), packTotal)
	}
}

// TestThePackingOfRemoteEmojisIsBatched checks that the custom emojis of the
// reactions and of the text of a page of notes of other instances are read in a
// bounded number of queries.
//
// A note of another instance may carry the emoji of the instance of its author
// in its reactions and in its text, and every emoji names its own host. The
// packing of a page used to read one emoji at a time, so a page of notes of ten
// instances sent a query for every emoji of every note.
func TestThePackingOfRemoteEmojisIsBatched(t *testing.T) {
	ctx := context.Background()
	dbtest.Pool(t)
	url := dbtest.URL(t)

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("read the address of the database: %v", err)
	}
	tracer := &queryTracer{calls: map[string]int{}}
	cfg.ConnConfig.Tracer = tracer

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open the traced pool: %v", err)
	}
	defer pool.Close()

	viewer := anAccount(t, ctx, pool, "viewer")

	const authors = 10
	now := time.Now()
	noteIDs := make([]string, 0, authors)
	for i := 0; i < authors; i++ {
		host := fmt.Sprintf("remote%02d.example", i)
		name := fmt.Sprintf("author%02d", i)
		userID := mid.AID(now.Add(-time.Duration(i+1) * time.Minute))
		if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestThePackingOfRemoteEmojisIsBatched01,
			userID, name, host, "https://"+host+"/users/"+name); err != nil {
			t.Fatalf("write the account %s: %v", name, err)
		}

		emojiName := fmt.Sprintf("emoji%02d", i)
		emojiURL := "https://" + host + "/emoji/" + emojiName + ".png"
		if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestThePackingOfRemoteEmojisIsBatched02,
			"e"+userID, emojiName, host, emojiURL); err != nil {
			t.Fatalf("write the emoji of %s: %v", host, err)
		}

		noteID := mid.AID(now.Add(-time.Duration(i+1) * time.Second))
		reaction := fmt.Sprintf(":%s@%s:", emojiName, host)
		if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestThePackingOfRemoteEmojisIsBatched03,
			noteID, userID, fmt.Sprintf("note %d", i),
			fmt.Sprintf(`{"%s": 1}`, reaction), []string{emojiName}); err != nil {
			t.Fatalf("write the note of %s: %v", host, err)
		}
		noteIDs = append(noteIDs, noteID)
	}

	queries := sqlc.New(pool)
	notesService := note.NewService(pool, queries, &config.Config{})
	page, err := notesService.FindByIDs(ctx, noteIDs)
	if err != nil {
		t.Fatalf("read the notes: %v", err)
	}

	tracer.reset()
	start := time.Now()
	packed, err := notesService.PackMany(ctx, page, viewer, note.PackOptions{Detail: true})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("pack the notes: %v", err)
	}
	calls, total := tracer.snapshot()
	t.Logf("packing: %d notes, %d queries, %s", len(packed), total, elapsed)
	t.Logf("packing queries: %s", formatCalls(calls))

	if len(packed) != authors {
		t.Fatalf("the page holds %d notes, want %d", len(packed), authors)
	}

	// The emojis of the page are read for the whole page, so the number of the
	// queries may not grow with the number of the instances of the notes.
	if total > 10 {
		t.Fatalf("the packing of %d notes sent %d queries, want a bounded number", len(packed), total)
	}

	// The addresses of the emojis are still the ones of the instance of the
	// note, both for the reactions and for the text.
	first := map[string]any{}
	for _, note := range packed {
		if note["id"] == noteIDs[0] {
			first = note
			break
		}
	}
	reactionEmojis, _ := first["reactionEmojis"].(map[string]string)
	if got := reactionEmojis["emoji00@remote00.example"]; got != "https://remote00.example/emoji/emoji00.png" {
		t.Fatalf("the reaction emoji reads %q", got)
	}
	noteEmojis, _ := first["emojis"].(map[string]string)
	if got := noteEmojis["emoji00"]; got != "https://remote00.example/emoji/emoji00.png" {
		t.Fatalf("the emoji of the text reads %q", got)
	}
}

// TestThePartialNotesOfAPageAreReadTogether checks that the part of a batch of
// notes is read in a bounded number of queries.
//
// The part of a note answers whether the caller may see it and the emojis of
// its reactions. The rule of the followings and the emojis used to be read for
// every note on its own, so a batch of notes of the accounts the caller follows
// sent a query for every note.
func TestThePartialNotesOfAPageAreReadTogether(t *testing.T) {
	ctx := context.Background()
	dbtest.Pool(t)
	url := dbtest.URL(t)

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("read the address of the database: %v", err)
	}
	tracer := &queryTracer{calls: map[string]int{}}
	cfg.ConnConfig.Tracer = tracer
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open the traced pool: %v", err)
	}
	defer pool.Close()

	viewer := anAccount(t, ctx, pool, "viewer")

	const count = 20
	now := time.Now()
	noteIDs := make([]string, 0, count)
	for i := 0; i < count; i++ {
		author := anAccount(t, ctx, pool, fmt.Sprintf("author%02d", i))
		if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestThePartialNotesOfAPageAreReadTogether01,
			mid.AID(now.Add(-time.Duration(i+1)*time.Minute)), author.ID, viewer.ID); err != nil {
			t.Fatalf("follow the author %s: %v", author.Username, err)
		}

		host := fmt.Sprintf("remote%02d.example", i)
		emojiName := fmt.Sprintf("emoji%02d", i)
		if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestThePartialNotesOfAPageAreReadTogether02,
			"e"+mid.AID(now.Add(-time.Duration(i+1)*time.Minute)), emojiName, host,
			"https://"+host+"/emoji/"+emojiName+".png"); err != nil {
			t.Fatalf("write the emoji of %s: %v", host, err)
		}

		noteID := mid.AID(now.Add(-time.Duration(i+1) * time.Second))
		reaction := fmt.Sprintf(":%s@%s:", emojiName, host)
		if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestThePartialNotesOfAPageAreReadTogether03,
			noteID, author.ID, fmt.Sprintf("note %d", i),
			fmt.Sprintf(`{"%s": 1}`, reaction)); err != nil {
			t.Fatalf("write the note of %s: %v", author.Username, err)
		}
		noteIDs = append(noteIDs, noteID)
	}

	queries := sqlc.New(pool)
	notesService := note.NewService(pool, queries, &config.Config{})

	tracer.reset()
	start := time.Now()
	partial, err := notesService.Partial(ctx, noteIDs, viewer)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("read the part of the notes: %v", err)
	}
	calls, total := tracer.snapshot()
	t.Logf("partial: %d notes, %d queries, %s", len(partial), total, elapsed)
	t.Logf("partial queries: %s", formatCalls(calls))

	if len(partial) != count {
		t.Fatalf("the part holds %d notes, want %d", len(partial), count)
	}

	// The followings of the caller and the emojis of the page are read for the
	// whole page, so the number of the queries may not grow with the notes.
	if total > 8 {
		t.Fatalf("the part of %d notes sent %d queries, want a bounded number", len(partial), total)
	}
}

// TestThePinnedNotesOfAProfileArePackedTogether checks that the notes an
// account pins are packed in a bounded number of queries.
//
// The packing of a profile packs the pinned notes one at a time, so a profile
// with a handful of pins sent a round of queries for every pin.
func TestThePinnedNotesOfAProfileArePackedTogether(t *testing.T) {
	ctx := context.Background()
	dbtest.Pool(t)
	url := dbtest.URL(t)

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("read the address of the database: %v", err)
	}
	tracer := &queryTracer{calls: map[string]int{}}
	cfg.ConnConfig.Tracer = tracer
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open the traced pool: %v", err)
	}
	defer pool.Close()

	viewer := anAccount(t, ctx, pool, "viewer")

	const count = 10
	now := time.Now()
	noteIDs := make([]string, 0, count)
	for i := 0; i < count; i++ {
		author := anAccount(t, ctx, pool, fmt.Sprintf("author%02d", i))
		noteID := mid.AID(now.Add(-time.Duration(i+1) * time.Second))
		if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestThePinnedNotesOfAProfileArePackedTogether01,
			noteID, author.ID, fmt.Sprintf("note %d", i)); err != nil {
			t.Fatalf("write the note of %s: %v", author.Username, err)
		}
		noteIDs = append(noteIDs, noteID)
	}

	queries := sqlc.New(pool)
	notesService := note.NewService(pool, queries, &config.Config{})

	tracer.reset()
	start := time.Now()
	packed, err := notesService.PackPinnedNotes(ctx, noteIDs, viewer)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("pack the pinned notes: %v", err)
	}
	calls, total := tracer.snapshot()
	t.Logf("pinned: %d notes, %d queries, %s", len(packed), total, elapsed)
	t.Logf("pinned queries: %s", formatCalls(calls))

	if len(packed) != count {
		t.Fatalf("the profile pins %d notes, want %d", len(packed), count)
	}

	// The authors of the pins are read for the whole list, so the number of
	// the queries may not grow with the number of the pins.
	if total > 10 {
		t.Fatalf("the packing of %d pins sent %d queries, want a bounded number", len(packed), total)
	}
}

// TestThePlanOfTheHomeTimeline explains the home timeline over a volume of
// notes, so that the plan of it is read where the query is slow.
//
// The test is skipped unless MIUNO_EXPLAIN is set, because it writes a couple
// of hundred thousand rows.
func TestThePlanOfTheHomeTimeline(t *testing.T) {
	if os.Getenv("MIUNO_EXPLAIN") == "" {
		t.Skip("set MIUNO_EXPLAIN to explain the plan of the home timeline")
	}

	ctx := context.Background()
	dbtest.Pool(t)
	url := dbtest.URL(t)

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("read the address of the database: %v", err)
	}
	tracer := &queryTracer{calls: map[string]int{}}
	cfg.ConnConfig.Tracer = tracer

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open the traced pool: %v", err)
	}
	defer pool.Close()

	const (
		users = 2000
		notes = 200000
	)

	if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestThePlanOfTheHomeTimeline01, users); err != nil {
		t.Fatalf("write the accounts: %v", err)
	}

	const viewerID = "u0000000001"
	if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestThePlanOfTheHomeTimeline02, viewerID); err != nil {
		t.Fatalf("write the followings: %v", err)
	}

	if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestThePlanOfTheHomeTimeline03, users, notes); err != nil {
		t.Fatalf("write the notes: %v", err)
	}

	// The planner reads the statistics of the tables, and the rows were
	// written in one statement, so the statistics are written before the
	// plan is read.
	if _, err := pool.Exec(ctx, analyzeTimelineSQL); err != nil {
		t.Fatalf("read the statistics of the tables: %v", err)
	}

	queries := sqlc.New(pool)
	viewer, err := queries.UserOfID(ctx, viewerID)
	if err != nil {
		t.Fatalf("read the viewer: %v", err)
	}

	timelines := timeline.NewService(pool, queries, &config.Config{})

	tracer.reset()
	start := time.Now()
	page, err := timelines.Home(ctx, &viewer, timeline.Options{Limit: 10})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("read the timeline: %v", err)
	}
	if len(page) != 10 {
		t.Fatalf("the timeline holds %d notes, want 10", len(page))
	}
	t.Logf("home timeline over %d notes: %s", notes, elapsed)

	rows, err := pool.Query(ctx,
		"EXPLAIN (ANALYZE, BUFFERS, FORMAT TEXT) "+tracer.homeSQL, tracer.homeArgs...)
	if err != nil {
		t.Fatalf("explain the timeline: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		line := ""
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("read the plan: %v", err)
		}
		t.Log(line)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the plan: %v", err)
	}
}

// formatCalls renders the counts of the queries so that a test reads them.
func formatCalls(calls map[string]int) string {
	names := make([]string, 0, len(calls))
	for name := range calls {
		names = append(names, name)
	}
	sort.Strings(names)

	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, fmt.Sprintf("%s=%d", name, calls[name]))
	}
	return strings.Join(out, " ")
}
