//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package bubblegame_test

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/core/bubblegame"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/dbtest_test/anAccount-01.sql
var sqlFixturedbtesttestanAccount01 string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// anAccount writes an account down and answers with its identifier.
func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, name string) string {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestanAccount01, id, name); err != nil {
		t.Fatalf("write the account %s: %v", name, err)
	}
	return id
}

// aRecord answers with a record of a score, seeded at the given moment.
func aRecord(t *testing.T, ctx context.Context, service *bubblegame.Service, ownerID, gameMode string, score int32, seededAt time.Time) {
	t.Helper()

	err := service.Register(ctx, ownerID, bubblegame.Record{
		Score:       score,
		Seed:        fmt.Sprintf("%d", seededAt.UnixMilli()),
		Logs:        []byte(`[[0,0]]`),
		GameMode:    gameMode,
		GameVersion: 1,
	}, time.Now())
	if err != nil {
		t.Fatalf("write a record of %d: %v", score, err)
	}
}

// TestARecordIsWrittenAndRanked checks what a record keeps and how the
// ranking reads it.
func TestARecordIsWrittenAndRanked(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := bubblegame.NewService(sqlc.New(pool))
	alice := anAccount(t, ctx, pool, "alice")
	seededAt := time.Now().Add(-time.Minute).Truncate(time.Millisecond)

	aRecord(t, ctx, service, alice, "normal", 42, seededAt)

	records, err := service.Ranking(ctx, "normal", time.Now())
	if err != nil {
		t.Fatalf("read the ranking: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("the ranking holds %d records, want 1", len(records))
	}
	if records[0].UserID != alice || records[0].Score != 42 || records[0].Seed != fmt.Sprintf("%d", seededAt.UnixMilli()) {
		t.Fatalf("the record is %+v", records[0])
	}
	if !records[0].SeededAt.Time.Equal(seededAt) || records[0].IsVerified {
		t.Fatalf("the record is %+v", records[0])
	}

	other, err := service.Ranking(ctx, "hard", time.Now())
	if err != nil {
		t.Fatalf("read the ranking of another mode: %v", err)
	}
	if len(other) != 0 {
		t.Fatalf("the ranking of another mode holds %d records", len(other))
	}
}

// TestARecordWithAnInvalidSeedIsRefused checks the three seeds the upstream
// endpoint refuses.
func TestARecordWithAnInvalidSeedIsRefused(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := bubblegame.NewService(sqlc.New(pool))
	alice := anAccount(t, ctx, pool, "alice")
	now := time.Now()

	seeds := map[string]string{
		"no digits": "not a moment",
		"future":    fmt.Sprintf("%d", now.Add(time.Hour).UnixMilli()),
		"too old":   fmt.Sprintf("%d", now.Add(-6*time.Hour).UnixMilli()),
	}
	for name, seed := range seeds {
		err := service.Register(ctx, alice, bubblegame.Record{
			Score:       1,
			Seed:        seed,
			Logs:        []byte(`[]`),
			GameMode:    "normal",
			GameVersion: 1,
		}, now)
		if !errors.Is(err, bubblegame.ErrInvalidSeed) {
			t.Errorf("%s: the error is %v, want ErrInvalidSeed", name, err)
		}
	}

	records, err := service.Ranking(ctx, "normal", now)
	if err != nil {
		t.Fatalf("read the ranking: %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("the ranking holds %d records, want none", len(records))
	}
}

// TestTheRankingIsTheBestTenOfTheWeek checks the order, the length and the
// age of the ranking.
func TestTheRankingIsTheBestTenOfTheWeek(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	service := bubblegame.NewService(queries)
	alice := anAccount(t, ctx, pool, "alice")
	now := time.Now()

	for i := int32(0); i < 12; i++ {
		aRecord(t, ctx, service, alice, "normal", i, now.Add(-time.Duration(i)*time.Minute))
	}

	// A record of eight days ago is outside the week. Write it through the
	// query of the insert, because the service refuses a seed that old.
	err := queries.BubbleGameRecordInsert(ctx, sqlc.BubbleGameRecordInsertParams{
		ID:          mid.AID(now),
		UserID:      alice,
		SeededAt:    pgtype.Timestamptz{Time: now.Add(-8 * 24 * time.Hour), Valid: true},
		Seed:        fmt.Sprintf("%d", now.Add(-8*24*time.Hour).UnixMilli()),
		GameVersion: 1,
		GameMode:    "normal",
		Score:       1000,
		Logs:        []byte(`[]`),
	})
	if err != nil {
		t.Fatalf("write the old record: %v", err)
	}

	records, err := service.Ranking(ctx, "normal", now)
	if err != nil {
		t.Fatalf("read the ranking: %v", err)
	}
	if len(records) != 10 {
		t.Fatalf("the ranking holds %d records, want 10", len(records))
	}
	for i, record := range records {
		want := int32(11 - i)
		if record.Score != want {
			t.Fatalf("the record %d has the score %d, want %d", i, record.Score, want)
		}
	}
}
