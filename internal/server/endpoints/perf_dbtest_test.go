//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	_ "embed"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/abuse"
	"github.com/PaloMiku/miuno/internal/core/blocking"
	"github.com/PaloMiku/miuno/internal/core/channel"
	"github.com/PaloMiku/miuno/internal/core/favorite"
	"github.com/PaloMiku/miuno/internal/core/hashtag"
	"github.com/PaloMiku/miuno/internal/core/invite"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/muting"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
)

//go:embed testdata/sql/perf_dbtest_test/TestTheFavoritesOfAPageArePackedTogether-01.sql
var sqlFixtureperfdbtesttestTestTheFavoritesOfAPageArePackedTogether01 string

//go:embed testdata/sql/perf_dbtest_test/TestTheAccountsOfAHashtagArePackedTogether-01.sql
var sqlFixtureperfdbtesttestTestTheAccountsOfAHashtagArePackedTogether01 string

// queryTracer counts the queries of a pool by the name the compiler gave them.
type queryTracer struct {
	mu    sync.Mutex
	calls map[string]int
	total int
}

func (q *queryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.total++
	q.calls[queryName(data.SQL)]++
	return ctx
}

func (q *queryTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (q *queryTracer) reset() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.calls = map[string]int{}
	q.total = 0
}

func (q *queryTracer) snapshot() (map[string]int, int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make(map[string]int, len(q.calls))
	for name, count := range q.calls {
		out[name] = count
	}
	return out, q.total
}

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

// TestTheAccountsOfABulkLookupArePackedTogether checks that the accounts of a
// bulk lookup are packed in a bounded number of queries.
//
// The lookup read and packed every account on its own, and asked the database
// whether every account blocked the caller on its own.
func TestTheAccountsOfABulkLookupArePackedTogether(t *testing.T) {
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

	const count = 20
	ids := make([]any, 0, count)
	for i := 0; i < count; i++ {
		account := anEndpointAccount(t, ctx, pool, fmt.Sprintf("account%02d", i))
		ids = append(ids, account.ID)
	}

	queries := sqlc.New(pool)
	deps := &api.Deps{
		Queries: queries,
		Users:   user.NewService(pool, queries, &config.Config{}),
	}

	tracer.reset()
	start := time.Now()
	out, err := usersShow(ctx, &api.Request{
		Params: api.Params{"userIds": ids},
		Deps:   deps,
	})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("read the accounts: %v", err)
	}
	calls, total := tracer.snapshot()
	t.Logf("accounts: %d accounts, %d queries, %s", count, total, elapsed)
	t.Logf("accounts queries: %s", formatCalls(calls))

	packed, ok := out.([]any)
	if !ok || len(packed) != count {
		t.Fatalf("the lookup answers %v accounts, want %d", out, count)
	}

	if total > 10 {
		t.Fatalf("the packing of %d accounts sent %d queries, want a bounded number", count, total)
	}
}

// TestTheReactionsOfANoteArePackedTogether checks that the accounts of the
// reactions of a note are packed in a bounded number of queries.
func TestTheReactionsOfANoteArePackedTogether(t *testing.T) {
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

	viewer := anEndpointAccount(t, ctx, pool, "viewer")

	const count = 20
	now := time.Now()
	reactions := make([]*sqlc.NoteReaction, 0, count)
	for i := 0; i < count; i++ {
		account := anEndpointAccount(t, ctx, pool, fmt.Sprintf("account%02d", i))
		reactions = append(reactions, &sqlc.NoteReaction{
			ID:       mid.AID(now.Add(-time.Duration(i+1) * time.Millisecond)),
			UserID:   account.ID,
			Reaction: "👍",
		})
	}

	queries := sqlc.New(pool)
	req := &api.Request{
		Deps: &api.Deps{Users: user.NewService(pool, queries, &config.Config{})},
	}

	tracer.reset()
	start := time.Now()
	out, err := packReactions(ctx, req, reactions, viewer)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("pack the reactions: %v", err)
	}
	calls, total := tracer.snapshot()
	t.Logf("reactions: %d reactions, %d queries, %s", count, total, elapsed)
	t.Logf("reactions queries: %s", formatCalls(calls))

	packed, ok := out.([]any)
	if !ok || len(packed) != count {
		t.Fatalf("the packing answers %d reactions, want %d", len(packed), count)
	}

	if total > 10 {
		t.Fatalf("the packing of %d reactions sent %d queries, want a bounded number", count, total)
	}
}

// TestTheAccountsOfASearchArePackedTogether checks that the accounts of a
// search are packed in a bounded number of queries.
//
// The search packed every account on its own.
func TestTheAccountsOfASearchArePackedTogether(t *testing.T) {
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

	viewer := anEndpointAccount(t, ctx, pool, "viewer")

	const count = 20
	accounts := make([]*sqlc.User, 0, count)
	for i := 0; i < count; i++ {
		accounts = append(accounts, anEndpointAccount(t, ctx, pool, fmt.Sprintf("account%02d", i)))
	}

	queries := sqlc.New(pool)
	service := user.NewService(pool, queries, &config.Config{})
	req := &api.Request{Deps: &api.Deps{Users: service}}

	// The packing of an account on its own is what the search paid per account.
	tracer.reset()
	for _, account := range accounts {
		if _, err := service.Pack(ctx, account, user.PackOptions{Schema: user.SchemaDetailed, Me: viewer}); err != nil {
			t.Fatalf("pack the account: %v", err)
		}
	}
	_, perAccount := tracer.snapshot()
	t.Logf("search: the per-account path sent %d queries for %d accounts", perAccount, count)

	tracer.reset()
	start := time.Now()
	out, err := packUsers(ctx, req, accounts, viewer, true)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("pack the accounts: %v", err)
	}
	calls, total := tracer.snapshot()
	t.Logf("search: %d accounts, %d queries, %s", count, total, elapsed)
	t.Logf("search queries: %s", formatCalls(calls))

	packed, ok := out.([]any)
	if !ok || len(packed) != count {
		t.Fatalf("the search answers %d accounts, want %d", len(packed), count)
	}

	if total > 12 {
		t.Fatalf("the packing of %d accounts sent %d queries, want a bounded number", count, total)
	}
}

// TestTheBlocksAndMutesOfAPageArePackedTogether checks that a page of blocks
// and a page of mutes are packed in a bounded number of queries.
//
// Both pages read and packed the account of every row on its own.
func TestTheBlocksAndMutesOfAPageArePackedTogether(t *testing.T) {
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

	viewer := anEndpointAccount(t, ctx, pool, "viewer")

	const count = 15
	now := time.Now()
	blocks := make([]sqlc.Blocking, 0, count)
	mutes := make([]sqlc.Muting, 0, count)
	for i := 0; i < count; i++ {
		account := anEndpointAccount(t, ctx, pool, fmt.Sprintf("account%02d", i))
		blocks = append(blocks, sqlc.Blocking{
			ID:        mid.AID(now.Add(-time.Duration(i+1) * time.Second)),
			BlockerID: viewer.ID,
			BlockeeID: account.ID,
		})
		mutes = append(mutes, sqlc.Muting{
			ID:      mid.AID(now.Add(-time.Duration(i+1) * time.Second)),
			MuterID: viewer.ID,
			MuteeID: account.ID,
		})
	}

	queries := sqlc.New(pool)
	blockings := blocking.NewService(pool, queries, &config.Config{})
	mutings := muting.NewService(pool, queries, &config.Config{})

	for _, page := range []struct {
		name string
		run  func() ([]map[string]any, error)
		one  func() error
	}{
		{
			name: "blocks",
			one: func() error {
				for _, item := range blocks {
					if _, err := blockings.Pack(ctx, item, viewer); err != nil {
						return err
					}
				}
				return nil
			},
			run: func() ([]map[string]any, error) { return blockings.PackMany(ctx, blocks, viewer) },
		},
		{
			name: "mutes",
			one: func() error {
				for _, item := range mutes {
					if _, err := mutings.Pack(ctx, item, viewer); err != nil {
						return err
					}
				}
				return nil
			},
			run: func() ([]map[string]any, error) { return mutings.PackMany(ctx, mutes, viewer) },
		},
	} {
		tracer.reset()
		if err := page.one(); err != nil {
			t.Fatalf("pack the %s one by one: %v", page.name, err)
		}
		_, perRow := tracer.snapshot()

		tracer.reset()
		start := time.Now()
		out, err := page.run()
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("pack the %s: %v", page.name, err)
		}
		calls, total := tracer.snapshot()
		t.Logf("%s: the per-row path sent %d queries for %d rows", page.name, perRow, count)
		t.Logf("%s: %d rows, %d queries, %s", page.name, len(out), total, elapsed)
		t.Logf("%s queries: %s", page.name, formatCalls(calls))

		if len(out) != count {
			t.Fatalf("the page holds %d %s, want %d", len(out), page.name, count)
		}
		if total > 10 {
			t.Fatalf("the packing of %d %s sent %d queries, want a bounded number", count, page.name, total)
		}
	}
}

// TestTheAbuseReportsOfAPageArePackedTogether checks that a page of abuse
// reports is packed in a bounded number of queries.
//
// The page read and packed the accounts of every report on its own.
func TestTheAbuseReportsOfAPageArePackedTogether(t *testing.T) {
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

	moderator := anEndpointAccount(t, ctx, pool, "moderator")

	const count = 15
	now := time.Now()
	reports := make([]sqlc.AbuseUserReport, 0, count)
	for i := 0; i < count; i++ {
		reporter := anEndpointAccount(t, ctx, pool, fmt.Sprintf("reporter%02d", i))
		target := anEndpointAccount(t, ctx, pool, fmt.Sprintf("target%02d", i))
		reports = append(reports, sqlc.AbuseUserReport{
			ID:           mid.AID(now.Add(-time.Duration(i+1) * time.Second)),
			ReporterID:   reporter.ID,
			TargetUserID: target.ID,
			AssigneeID:   &moderator.ID,
		})
	}

	queries := sqlc.New(pool)
	service := abuse.NewService(pool, queries, &config.Config{})

	tracer.reset()
	for i := range reports {
		if _, err := service.Pack(ctx, &reports[i]); err != nil {
			t.Fatalf("pack the report: %v", err)
		}
	}
	_, perReport := tracer.snapshot()
	t.Logf("abuse: the per-report path sent %d queries for %d reports", perReport, count)

	tracer.reset()
	start := time.Now()
	out, err := service.PackMany(ctx, reports)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("pack the reports: %v", err)
	}
	calls, total := tracer.snapshot()
	t.Logf("abuse: %d reports, %d queries, %s", len(out), total, elapsed)
	t.Logf("abuse queries: %s", formatCalls(calls))

	if len(out) != count {
		t.Fatalf("the page holds %d reports, want %d", len(out), count)
	}
	if out[0]["id"] != reports[0].ID {
		t.Fatalf("the page starts with %v, want %s", out[0]["id"], reports[0].ID)
	}

	if total > 10 {
		t.Fatalf("the packing of %d reports sent %d queries, want a bounded number", count, total)
	}
}

// TestTheModerationLogOfAPageIsPackedTogether checks that a page of moderation
// actions is packed in a bounded number of queries.
//
// The page read and packed the moderator of every action on its own.
func TestTheModerationLogOfAPageIsPackedTogether(t *testing.T) {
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

	moderator := anEndpointAccount(t, ctx, pool, "moderator")

	const count = 15
	now := time.Now()
	logs := make([]sqlc.ModerationLog, 0, count)
	for i := 0; i < count; i++ {
		logs = append(logs, sqlc.ModerationLog{
			ID:     mid.AID(now.Add(-time.Duration(i+1) * time.Second)),
			UserID: moderator.ID,
			Type:   "updateUserNote",
			Info:   []byte(`{"userId":"x"}`),
		})
	}

	queries := sqlc.New(pool)
	service := moderationlog.NewPacker(queries, user.NewService(pool, queries, &config.Config{}))

	tracer.reset()
	for i := range logs {
		if _, err := service.Pack(ctx, &logs[i]); err != nil {
			t.Fatalf("pack the action: %v", err)
		}
	}
	_, perLog := tracer.snapshot()
	t.Logf("moderation log: the per-action path sent %d queries for %d actions", perLog, count)

	tracer.reset()
	start := time.Now()
	out, err := service.PackMany(ctx, logs)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("pack the actions: %v", err)
	}
	calls, total := tracer.snapshot()
	t.Logf("moderation log: %d actions, %d queries, %s", len(out), total, elapsed)
	t.Logf("moderation log queries: %s", formatCalls(calls))

	if len(out) != count {
		t.Fatalf("the page holds %d actions, want %d", len(out), count)
	}
	if out[0]["user"] == nil {
		t.Fatalf("the page lost the moderator of the first action")
	}

	if total > 10 {
		t.Fatalf("the packing of %d actions sent %d queries, want a bounded number", count, total)
	}
}

// TestTheFavoritesOfAPageArePackedTogether checks that a page of favorites is
// packed in a bounded number of queries.
//
// The page read and packed the note of every favorite on its own.
func TestTheFavoritesOfAPageArePackedTogether(t *testing.T) {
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

	viewer := anEndpointAccount(t, ctx, pool, "viewer")

	const count = 15
	now := time.Now()
	favorites := make([]sqlc.NoteFavorite, 0, count)
	for i := 0; i < count; i++ {
		noteID := mid.AID(now.Add(-time.Duration(i+1) * time.Second))
		if _, err := pool.Exec(ctx, sqlFixtureperfdbtesttestTestTheFavoritesOfAPageArePackedTogether01, noteID, viewer.ID, fmt.Sprintf("note %02d", i)); err != nil {
			t.Fatalf("write the note: %v", err)
		}
		favorites = append(favorites, sqlc.NoteFavorite{
			ID:     mid.AID(now.Add(-time.Duration(i+1) * time.Second)),
			UserID: viewer.ID,
			NoteID: noteID,
		})
	}

	queries := sqlc.New(pool)
	service := favorite.NewService(pool, queries, &config.Config{})

	tracer.reset()
	for _, item := range favorites {
		if _, err := service.Pack(ctx, item, viewer); err != nil {
			t.Fatalf("pack the favorite: %v", err)
		}
	}
	_, perFavorite := tracer.snapshot()
	t.Logf("favorites: the per-favorite path sent %d queries for %d favorites", perFavorite, count)

	tracer.reset()
	start := time.Now()
	out, err := service.PackMany(ctx, favorites, viewer)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("pack the favorites: %v", err)
	}
	calls, total := tracer.snapshot()
	t.Logf("favorites: %d favorites, %d queries, %s", len(out), total, elapsed)
	t.Logf("favorites queries: %s", formatCalls(calls))

	if len(out) != count {
		t.Fatalf("the page holds %d favorites, want %d", len(out), count)
	}
	if out[0]["noteId"] != favorites[0].NoteID {
		t.Fatalf("the page starts with %v, want %s", out[0]["noteId"], favorites[0].NoteID)
	}

	if total > 12 {
		t.Fatalf("the packing of %d favorites sent %d queries, want a bounded number", count, total)
	}
}

// TestTheInvitationCodesOfAPageArePackedTogether checks that a page of
// invitation codes is packed in a bounded number of queries.
//
// The page read and packed the accounts of every code on its own.
func TestTheInvitationCodesOfAPageArePackedTogether(t *testing.T) {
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

	moderator := anEndpointAccount(t, ctx, pool, "moderator")
	used := anEndpointAccount(t, ctx, pool, "used")

	const count = 15
	now := time.Now()
	usedAt := now.Add(-time.Hour)
	tickets := make([]sqlc.RegistrationTicket, 0, count)
	for i := 0; i < count; i++ {
		ticket := sqlc.RegistrationTicket{
			ID:          mid.AID(now.Add(-time.Duration(i+1) * time.Second)),
			Code:        fmt.Sprintf("code%02d", i),
			CreatedByID: &moderator.ID,
		}
		if i%2 == 0 {
			ticket.UsedByID = &used.ID
			ticket.UsedAt = pgtype.Timestamptz{Time: usedAt, Valid: true}
		}
		tickets = append(tickets, ticket)
	}

	queries := sqlc.New(pool)
	service := invite.NewService(pool, queries, &config.Config{})

	tracer.reset()
	for i := range tickets {
		if _, err := service.Pack(ctx, &tickets[i], invite.PackOptions{Me: moderator}); err != nil {
			t.Fatalf("pack the code: %v", err)
		}
	}
	_, perTicket := tracer.snapshot()
	t.Logf("invites: the per-code path sent %d queries for %d codes", perTicket, count)

	tracer.reset()
	start := time.Now()
	out, err := service.PackMany(ctx, tickets, invite.PackOptions{Me: moderator})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("pack the codes: %v", err)
	}
	calls, total := tracer.snapshot()
	t.Logf("invites: %d codes, %d queries, %s", len(out), total, elapsed)
	t.Logf("invites queries: %s", formatCalls(calls))

	if len(out) != count {
		t.Fatalf("the page holds %d codes, want %d", len(out), count)
	}
	if out[0]["createdBy"] == nil || out[0]["usedBy"] == nil {
		t.Fatalf("the page lost the accounts of the codes")
	}

	if total > 6 {
		t.Fatalf("the packing of %d codes sent %d queries, want a bounded number", count, total)
	}
}

// TestTheChannelsOfAPageArePackedTogether checks that a page of channels is
// packed in a bounded number of queries.
//
// The page read the relations of the caller to every channel on its own: the
// follow, the favorite, the mute and the read marker.
func TestTheChannelsOfAPageArePackedTogether(t *testing.T) {
	ctx := context.Background()
	setup := dbtest.Pool(t)
	url := dbtest.URL(t)

	viewer := anEndpointAccount(t, ctx, setup, "viewer")

	const count = 10
	channels := make([]*sqlc.Channel, 0, count)
	for i := 0; i < count; i++ {
		channels = append(channels, anEndpointChannel(t, ctx, setup, viewer, fmt.Sprintf("channel%02d", i)))
	}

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

	service := channel.NewService(pool, sqlc.New(pool), &config.Config{}, nil)

	tracer.reset()
	for _, c := range channels {
		if _, err := service.Pack(ctx, c, channel.PackOptions{Me: viewer}); err != nil {
			t.Fatalf("pack the channel: %v", err)
		}
	}
	_, perChannel := tracer.snapshot()
	t.Logf("channels: the per-channel path sent %d queries for %d channels", perChannel, count)

	tracer.reset()
	start := time.Now()
	out, err := service.PackMany(ctx, channels, channel.PackOptions{Me: viewer})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("pack the channels: %v", err)
	}
	calls, total := tracer.snapshot()
	t.Logf("channels: %d channels, %d queries, %s", len(out), total, elapsed)
	t.Logf("channels queries: %s", formatCalls(calls))

	if len(out) != count {
		t.Fatalf("the page holds %d channels, want %d", len(out), count)
	}
	if out[0]["isFollowing"] != false || out[0]["hasUnreadNote"] != false {
		t.Fatalf("the page carries the relations of the caller: %v", out[0])
	}

	if total > 6 {
		t.Fatalf("the packing of %d channels sent %d queries, want a bounded number", count, total)
	}
}

// TestTheAccountsOfAHashtagArePackedTogether checks that the accounts that
// hold a hashtag are packed in a bounded number of queries.
//
// The page read and packed every account on its own.
func TestTheAccountsOfAHashtagArePackedTogether(t *testing.T) {
	ctx := context.Background()
	setup := dbtest.Pool(t)
	url := dbtest.URL(t)

	const count = 15
	accounts := make([]*sqlc.User, 0, count)
	for i := 0; i < count; i++ {
		account := anEndpointAccount(t, ctx, setup, fmt.Sprintf("tagged%02d", i))
		if _, err := setup.Exec(ctx, sqlFixtureperfdbtesttestTestTheAccountsOfAHashtagArePackedTogether01, "tagged", account.ID); err != nil {
			t.Fatalf("tag the account: %v", err)
		}
		account.Tags = []string{"tagged"}
		accounts = append(accounts, account)
	}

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

	queries := sqlc.New(pool)
	users := user.NewService(pool, queries, &config.Config{})
	req := &api.Request{
		Params: api.Params{"tag": "tagged", "sort": "-follower", "limit": float64(50)},
		Deps: &api.Deps{
			Users:    users,
			Hashtags: hashtag.NewService(pool, queries, &config.Config{}),
		},
	}

	// The packing of an account on its own is what the page paid per account.
	tracer.reset()
	for _, account := range accounts {
		if _, err := users.Pack(ctx, account, user.PackOptions{Schema: user.SchemaDetailed}); err != nil {
			t.Fatalf("pack the account: %v", err)
		}
	}
	_, perAccount := tracer.snapshot()
	t.Logf("hashtag: the per-account path sent %d queries for %d accounts", perAccount, count)

	tracer.reset()
	start := time.Now()
	out, err := hashtagsUsers(ctx, req)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("read the accounts of the hashtag: %v", err)
	}
	calls, total := tracer.snapshot()
	packed, ok := out.([]any)
	if !ok || len(packed) != count {
		t.Fatalf("the page holds %v accounts, want %d", out, count)
	}
	t.Logf("hashtag: %d accounts, %d queries, %s", len(packed), total, elapsed)
	t.Logf("hashtag queries: %s", formatCalls(calls))

	if total > 12 {
		t.Fatalf("the packing of %d accounts sent %d queries, want a bounded number", count, total)
	}
}
