//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package app_test

import (
	"context"
	_ "embed"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/app"
	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/fanout"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/dbtest_test/anAccount-01.sql
var sqlFixturedbtesttestanAccount01 string

//go:embed testdata/sql/dbtest_test/TestTheLocalNoteIsStored-01.sql
var sqlFixturedbtesttestTestTheLocalNoteIsStored01 string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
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

// A local post remains available after retiring antenna collection.
func TestTheLocalNoteIsStored(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	application := app.Build(&config.Config{}, pool, nil, fanout.NewStore(), nil, nil)
	alice := anAccount(t, ctx, pool, "alice")
	text := "hello"
	written, err := application.Notes.Create(ctx, alice, note.CreateOptions{Text: &text})
	if err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := pool.QueryRow(ctx, sqlFixturedbtesttestTestTheLocalNoteIsStored01, written.ID).Scan(&stored); err != nil || stored != text {
		t.Fatalf("stored note text %q, error %v", stored, err)
	}
}
