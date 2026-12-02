//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user_test

import (
	"context"
	_ "embed"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/entity_dbtest_test/TestHasUnreadChannelReadsTheMarkersOfTheAccount-01.sql
var sqlFixtureentitydbtesttestTestHasUnreadChannelReadsTheMarkersOfTheAccount01 string

//go:embed testdata/sql/entity_dbtest_test/TestHasUnreadChannelReadsTheMarkersOfTheAccount-02.sql
var sqlFixtureentitydbtesttestTestHasUnreadChannelReadsTheMarkersOfTheAccount02 string

//go:embed testdata/sql/entity_dbtest_test/TestHasUnreadChannelReadsTheMarkersOfTheAccount-03.sql
var sqlFixtureentitydbtesttestTestHasUnreadChannelReadsTheMarkersOfTheAccount03 string

//go:embed testdata/sql/entity_dbtest_test/TestHasUnreadChannelReadsTheMarkersOfTheAccount-04.sql
var sqlFixtureentitydbtesttestTestHasUnreadChannelReadsTheMarkersOfTheAccount04 string

//go:embed testdata/sql/entity_dbtest_test/TestHasUnreadChannelReadsTheMarkersOfTheAccount-05.sql
var sqlFixtureentitydbtesttestTestHasUnreadChannelReadsTheMarkersOfTheAccount05 string

//go:embed testdata/sql/entity_dbtest_test/TestHasUnreadChannelReadsTheMarkersOfTheAccount-06.sql
var sqlFixtureentitydbtesttestTestHasUnreadChannelReadsTheMarkersOfTheAccount06 string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// TestHasUnreadChannelReadsTheMarkersOfTheAccount checks that the read
// markers of the channels decide the unread answer, and that a favorite
// alone does not make the account unread.
func TestHasUnreadChannelReadsTheMarkersOfTheAccount(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)

	writeAccount := func(name string) *sqlc.User {
		t.Helper()
		id := mid.AID(time.Now())
		if _, err := pool.Exec(ctx, sqlFixtureentitydbtesttestTestHasUnreadChannelReadsTheMarkersOfTheAccount01, id, name); err != nil {
			t.Fatalf("write the account %s: %v", name, err)
		}
		account, err := user.NewService(pool, queries, &config.Config{}).FindByID(ctx, id)
		if err != nil {
			t.Fatalf("read the account %s: %v", name, err)
		}
		return account
	}

	alice := writeAccount("channel-reader")
	favorite := writeAccount("favorite-owner")

	writeChannel := func(name string) string {
		t.Helper()
		id := mid.AID(time.Now())
		if _, err := pool.Exec(ctx, sqlFixtureentitydbtesttestTestHasUnreadChannelReadsTheMarkersOfTheAccount02, id, favorite.ID, name); err != nil {
			t.Fatalf("write the channel %s: %v", name, err)
		}
		return id
	}

	if _, err := pool.Exec(ctx, sqlFixtureentitydbtesttestTestHasUnreadChannelReadsTheMarkersOfTheAccount03, mid.AID(time.Now()), alice.ID, writeChannel("a favorite")); err != nil {
		t.Fatalf("mark the channel as a favorite: %v", err)
	}

	if _, err := pool.Exec(ctx, sqlFixtureentitydbtesttestTestHasUnreadChannelReadsTheMarkersOfTheAccount04, mid.AID(time.Now()), writeChannel("a subscription"), alice.ID); err != nil {
		t.Fatalf("follow the channel: %v", err)
	}

	if _, err := pool.Exec(ctx, sqlFixtureentitydbtesttestTestHasUnreadChannelReadsTheMarkersOfTheAccount05,
		sqlc.At(time.Now().Add(-time.Minute)), favorite.ID); err != nil {
		t.Fatalf("write the last note of the channels: %v", err)
	}

	packed, err := user.NewService(pool, queries, &config.Config{}).Pack(ctx, alice, user.PackOptions{Schema: user.SchemaMeDetailed, Me: alice})
	if err != nil {
		t.Fatalf("pack the account: %v", err)
	}
	if got, ok := packed["hasUnreadChannel"].(bool); !ok || !got {
		t.Fatalf("hasUnreadChannel = %v, want true", packed["hasUnreadChannel"])
	}

	if _, err := pool.Exec(ctx, sqlFixtureentitydbtesttestTestHasUnreadChannelReadsTheMarkersOfTheAccount06,
		mid.AID(time.Now())); err != nil {
		t.Fatalf("write the marker: %v", err)
	}

	packed, err = user.NewService(pool, queries, &config.Config{}).Pack(ctx, alice, user.PackOptions{Schema: user.SchemaMeDetailed, Me: alice})
	if err != nil {
		t.Fatalf("pack the account after the marker: %v", err)
	}
	if got, ok := packed["hasUnreadChannel"].(bool); !ok || got {
		t.Fatalf("hasUnreadChannel = %v, want false", packed["hasUnreadChannel"])
	}
}
