//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/server/api"
)

func TestAdminDatabaseStats(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	meta.Forget()
	t.Cleanup(meta.Forget)
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"user"}, []string{"id", "username", "usernameLower"},
		pgx.CopyFromRows([][]any{{"admin", "admin", "admin"}})); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"meta"}, []string{"id", "rootUserId"},
		pgx.CopyFromRows([][]any{{"x", "admin"}})); err != nil {
		t.Fatal(err)
	}
	queries := sqlc.New(pool)
	req := &api.Request{User: &api.User{ID: "admin"}, Deps: &api.Deps{Pool: pool, Queries: queries, Users: user.NewService(pool, queries, nil)}}
	tables, err := adminGetTableStats(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := tables.(map[string]any)["note"]; !ok {
		t.Fatal("table statistics omit note")
	}
	indexes, err := adminGetIndexStats(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range indexes.([]any) {
		if entry.(map[string]any)["tablename"] == "note" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("index statistics omit note indexes")
	}
	req.User = nil
	if _, err := adminGetTableStats(ctx, req); err == nil {
		t.Fatal("anonymous caller received table statistics")
	}
	if _, err := adminGetIndexStats(ctx, req); err == nil {
		t.Fatal("anonymous caller received index statistics")
	}
}
