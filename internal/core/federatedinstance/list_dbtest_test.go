//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federatedinstance

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

func TestListFiltersAndOrdersInstances(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	meta.Forget()
	t.Cleanup(meta.Forget)
	q := sqlc.New(pool)
	if _, err := q.MetaCreate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := q.MetaAdminUpdate(ctx, sqlc.MetaAdminUpdateParams{
		GivenBlockedhosts: true, Blockedhosts: []string{"a.example"},
		GivenSilencedhosts: true, Silencedhosts: []string{"c.example"},
	}); err != nil {
		t.Fatal(err)
	}
	t1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	t2, t3 := t1.Add(time.Hour), t1.Add(2*time.Hour)
	_, err := pool.CopyFrom(ctx, pgx.Identifier{"instance"},
		[]string{"id", "host", "firstRetrievedAt", "latestRequestReceivedAt", "usersCount", "notesCount", "followingCount", "followersCount", "isNotResponding", "suspensionState"},
		pgx.CopyFromRows([][]any{
			{"a", "a.example", t1, nil, 30, 20, 1, 4, false, "none"},
			{"b", "b.example", t2, t2, 10, 10, 2, 0, true, "manuallySuspended"},
			{"c", "c.example", t3, t3, 20, 30, 0, 3, false, "none"},
		}))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(pool, q)
	boolean := func(v bool) *bool { return &v }
	text := func(v string) *string { return &v }
	tests := []struct {
		name string
		opts ListOptions
		want []string
	}{
		{"default", ListOptions{}, []string{"c", "b", "a"}},
		{"unknown sort", ListOptions{Sort: "unknown"}, []string{"c", "b", "a"}},
		{"notes descending", ListOptions{Sort: "+notes"}, []string{"c", "a", "b"}},
		{"notes ascending", ListOptions{Sort: "-notes"}, []string{"b", "a", "c"}},
		{"users descending", ListOptions{Sort: "+users"}, []string{"a", "c", "b"}},
		{"users ascending", ListOptions{Sort: "-users"}, []string{"b", "c", "a"}},
		{"pubsub descending", ListOptions{Sort: "+pubSub"}, []string{"b", "a", "c"}},
		{"pubsub ascending", ListOptions{Sort: "-pubSub"}, []string{"c", "a", "b"}},
		{"following descending", ListOptions{Sort: "+following"}, []string{"b", "a", "c"}},
		{"following ascending", ListOptions{Sort: "-following"}, []string{"c", "a", "b"}},
		{"followers descending", ListOptions{Sort: "+followers"}, []string{"a", "c", "b"}},
		{"followers ascending", ListOptions{Sort: "-followers"}, []string{"b", "c", "a"}},
		{"first descending", ListOptions{Sort: "+firstRetrievedAt"}, []string{"c", "b", "a"}},
		{"first ascending", ListOptions{Sort: "-firstRetrievedAt"}, []string{"a", "b", "c"}},
		{"latest descending null last", ListOptions{Sort: "+latestRequestReceivedAt"}, []string{"c", "b", "a"}},
		{"latest ascending null first", ListOptions{Sort: "-latestRequestReceivedAt"}, []string{"a", "b", "c"}},
		{"blocked", ListOptions{Blocked: boolean(true)}, []string{"a"}},
		{"not blocked", ListOptions{Blocked: boolean(false)}, []string{"c", "b"}},
		{"silenced", ListOptions{Silenced: boolean(true)}, []string{"c"}},
		{"not responding", ListOptions{NotResponding: boolean(true)}, []string{"b"}},
		{"responding", ListOptions{NotResponding: boolean(false)}, []string{"c", "a"}},
		{"suspended", ListOptions{Suspended: boolean(true)}, []string{"b"}},
		{"not suspended", ListOptions{Suspended: boolean(false)}, []string{"c", "a"}},
		{"publishing", ListOptions{Publishing: boolean(true)}, []string{"b", "a"}},
		{"not publishing", ListOptions{Publishing: boolean(false)}, []string{"c"}},
		{"federating and not subscribing", ListOptions{Federating: boolean(true), Subscribing: boolean(false)}, []string{"b"}},
		{"host case insensitive", ListOptions{Host: text("A.EXAMPLE")}, []string{"a"}},
		{"host percent is literal", ListOptions{Host: text("%")}, []string{}},
		{"page", ListOptions{Limit: 1, Offset: 1}, []string{"b"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.opts.Limit == 0 {
				tc.opts.Limit = 10
			}
			rows, err := service.List(ctx, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			got := make([]string, 0, len(rows))
			for _, row := range rows {
				got = append(got, row.ID)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
	t.Run("pubsub breaks ties using followers", func(t *testing.T) {
		one := int32(1)
		if err := q.InstanceUpdate(ctx, sqlc.InstanceUpdateParams{ID: "b", GivenFollowingCount: true, FollowingCount: &one}); err != nil {
			t.Fatal(err)
		}
		for sort, want := range map[string][]string{
			"+pubSub": {"a", "b", "c"},
			"-pubSub": {"c", "b", "a"},
		} {
			rows, err := service.List(ctx, ListOptions{Sort: sort, Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			got := make([]string, 0, len(rows))
			for _, row := range rows {
				got = append(got, row.ID)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s: got %v, want %v", sort, got, want)
			}
		}
	})
	t.Run("empty host lists", func(t *testing.T) {
		if err := q.MetaAdminUpdate(ctx, sqlc.MetaAdminUpdateParams{
			GivenBlockedhosts: true, Blockedhosts: []string{},
			GivenSilencedhosts: true, Silencedhosts: []string{},
		}); err != nil {
			t.Fatal(err)
		}
		meta.Forget()
		rows, err := service.List(ctx, ListOptions{Silenced: boolean(true), Limit: 10})
		if err != nil || rows != nil {
			t.Fatalf("silenced with an empty list = %v, %v; want nil", rows, err)
		}
		rows, err = service.List(ctx, ListOptions{Blocked: boolean(true), Limit: 10})
		if err != nil || rows == nil || len(rows) != 0 {
			t.Fatalf("blocked with an empty list = %v, %v; want an empty slice", rows, err)
		}
	})
}

func BenchmarkListFirstRetrieved(b *testing.B) {
	ctx := context.Background()
	pool := dbtest.Pool(b)
	meta.Forget()
	b.Cleanup(meta.Forget)
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	rows := make([][]any, 25000)
	for i := range rows {
		rows[i] = []any{fmt.Sprintf("i%06d", i), fmt.Sprintf("i%06d.example", i), base.Add(time.Duration(i) * time.Second)}
	}
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"instance"}, []string{"id", "host", "firstRetrievedAt"}, pgx.CopyFromRows(rows)); err != nil {
		b.Fatal(err)
	}
	service := NewService(pool, sqlc.New(pool))
	if _, err := service.List(ctx, ListOptions{Sort: "-firstRetrievedAt", Limit: 20}); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := service.List(ctx, ListOptions{Sort: "-firstRetrievedAt", Limit: 20}); err != nil {
			b.Fatal(err)
		}
	}
}
