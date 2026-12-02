//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package settings

import (
	"context"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// DriveSettings writes the storage settings of the Drive into the row of the
// settings of the instance and drops the cache, so the test sees the write at
// once.
func DriveSettings(t testing.TB, ctx context.Context, pool *db.Pool, sets map[string]any) {
	t.Helper()
	// A fresh test database holds no row of the settings. The admin update
	// writes a row that is already there, so create it before writing the
	// settings of a test into it. The cache of another test must not stand in
	// for the row of this one.
	queries := sqlc.New(pool)
	if _, err := queries.MetaCreate(ctx); err != nil {
		t.Fatalf("create the settings of the instance: %v", err)
	}
	if err := meta.UpdateAdmin(ctx, queries, sets); err != nil {
		t.Fatalf("write the Drive settings: %v", err)
	}
	meta.Forget()
}

// DriveStorage keeps the files of a test in its own folder. The other
// settings are written as well so a test never inherits a location from the
// one before it.
func DriveStorage(t testing.TB, ctx context.Context, pool *db.Pool, folder string) {
	t.Helper()
	DriveSettings(t, ctx, pool, map[string]any{
		"driveFolder":                folder,
		"driveAllowNonDurableWrites": false,
		"drivePreviousFolders":       []string{},
		"drivePreviousS3":            []any{},
	})
}
