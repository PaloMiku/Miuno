//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package chart

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/dbtest"
)

func TestResyncCountsLocalAndRemoteRows(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)

	check := func(localUsers, remoteUsers, localNotes, remoteNotes int) {
		t.Helper()
		if _, err := Resync(ctx, pool); err != nil {
			t.Fatalf("resync charts: %v", err)
		}
		for _, tc := range []struct {
			def           *Definition
			local, remote int
		}{
			{Users, localUsers, remoteUsers},
			{Notes, localNotes, remoteNotes},
		} {
			for _, span := range []Span{SpanHour, SpanDay} {
				got, err := NewCounter(pool, tc.def).readLatest(ctx, pool, span, nil)
				if err != nil || got == nil {
					t.Fatalf("read %s %s: %v", tc.def.Name, span, err)
				}
				if got.values["local.total"] != tc.local || got.values["remote.total"] != tc.remote {
					t.Fatalf("%s %s totals = %d local, %d remote; want %d, %d", tc.def.Name, span,
						got.values["local.total"], got.values["remote.total"], tc.local, tc.remote)
				}
			}
		}
	}

	check(0, 0, 0, 0)
	_, err := pool.CopyFrom(ctx, pgx.Identifier{"user"}, []string{"id", "username", "usernameLower", "host"},
		pgx.CopyFromRows([][]any{{"local1", "alice", "alice", nil}, {"local2", "bob", "bob", nil}, {"remote1", "carol", "carol", "example.org"}}))
	if err != nil {
		t.Fatalf("seed users: %v", err)
	}
	_, err = pool.CopyFrom(ctx, pgx.Identifier{"note"}, []string{"id", "userId", "visibility", "userHost"},
		pgx.CopyFromRows([][]any{{"note1", "local1", "public", nil}, {"note2", "remote1", "public", "example.org"}, {"note3", "remote1", "public", "example.org"}}))
	if err != nil {
		t.Fatalf("seed notes: %v", err)
	}
	check(2, 1, 1, 2)
}

func TestCleanOnlyClearsExpiredDistinctValues(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	day := SpanDay.Bucket(time.Now().UTC())
	dates := []int64{day.Add(-3 * 24 * time.Hour).Unix(), day.Add(-2 * 24 * time.Hour).Unix(), day.Add(-24 * time.Hour).Unix()}
	charts := 0
	for _, def := range All() {
		if len(def.TemporaryColumns()) == 0 {
			continue
		}
		charts++
		columns := []string{"id", "date"}
		if def.Grouped {
			columns = append(columns, "group")
		}
		for _, column := range def.Columns {
			if column.UniqueIncrement {
				columns = append(columns, itemsName(column.Name))
			}
		}
		for _, span := range []Span{SpanHour, SpanDay} {
			rows := make([][]any, len(dates))
			for i, date := range dates {
				rows[i] = []any{int32(i + 1), int32(date)}
				if def.Grouped {
					rows[i] = append(rows[i], "group")
				}
				for j := 2; j < len(columns); j++ {
					if def.Grouped && j == 2 {
						continue
					}
					rows[i] = append(rows[i], []string{"reader"})
				}
			}
			if _, err := pool.CopyFrom(ctx, pgx.Identifier{span.Table(def.Name)}, columns, pgx.CopyFromRows(rows)); err != nil {
				t.Fatal(err)
			}
		}
	}
	count, err := Clean(ctx, pool)
	if err != nil || count != int64(2*charts) {
		t.Fatalf("cleaned %d rows, error %v; want %d rows", count, err, 2*charts)
	}
	for _, def := range All() {
		if len(def.TemporaryColumns()) == 0 {
			continue
		}
		for _, span := range []Span{SpanHour, SpanDay} {
			for i := range dates {
				row, err := NewCounter(pool, def).readRow(ctx, pool, span, i+1)
				if err != nil {
					t.Fatal(err)
				}
				want := 1
				if i == 1 {
					want = 0
				}
				for name, values := range row.items {
					if len(values) != want {
						t.Errorf("%s %s row %d %s: %d values, want %d", def.Name, span, i+1, name, len(values), want)
					}
				}
			}
		}
	}
}
