//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package db_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

func TestMigratorPreservesDataWhenRunAgain(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"user"}, []string{"id", "username", "usernameLower"},
		pgx.CopyFromRows([][]any{{"existing", "alice", "alice"}})); err != nil {
		t.Fatal(err)
	}
	if err := db.NewMigrator(pool).Up(ctx); err != nil {
		t.Fatalf("run applied migrations again: %v", err)
	}
	got, err := sqlc.New(pool).UserOfID(ctx, "existing")
	if err != nil || got.Username != "alice" {
		t.Fatalf("existing user after migration = %q, %v", got.Username, err)
	}
}
