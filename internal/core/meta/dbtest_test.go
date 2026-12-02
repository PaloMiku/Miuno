//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package meta_test

import (
	"context"
	"os"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// TestTheSettingsOfTheInstanceAreWritten proves that the administration writes
// the settings the caller names, and leaves the others alone.
//
// The upstream backend writes the settings that the caller names and keeps
// the others as they are; a setting that the caller takes away is written as
// nothing, and a setting that the caller does not name is not touched at all.
func TestTheSettingsOfTheInstanceAreWritten(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	if _, err := queries.MetaCreate(ctx); err != nil {
		t.Fatalf("write the settings of the instance: %v", err)
	}

	if err := meta.UpdateAdmin(ctx, queries, map[string]any{
		"bannerUrl":           "https://example.test/banner.png",
		"themeColor":         "#abcdef",
		"disableRegistration": true,
	}); err != nil {
		t.Fatalf("write the settings of the instance: %v", err)
	}

	settings, err := meta.LoadAdmin(ctx, sqlc.New(pool))
	if err != nil {
		t.Fatalf("read the settings of the instance: %v", err)
	}
	if settings["bannerUrl"] != "https://example.test/banner.png" {
		t.Fatalf("the instance holds the banner %v", settings["bannerUrl"])
	}
	if settings["themeColor"] != "#abcdef" {
		t.Fatalf("the instance holds the theme %v", settings["themeColor"])
	}
	if settings["disableRegistration"] != true {
		t.Fatalf("the instance holds the registration %v", settings["disableRegistration"])
	}

	// The setting that the caller takes away is written as nothing.
	if err := meta.UpdateAdmin(ctx, queries, map[string]any{
		"bannerUrl": nil,
	}); err != nil {
		t.Fatalf("take the banner of the instance away: %v", err)
	}

	settings, err = meta.LoadAdmin(ctx, sqlc.New(pool))
	if err != nil {
		t.Fatalf("read the settings of the instance: %v", err)
	}
	if settings["bannerUrl"] != nil {
		t.Fatalf("the instance still holds the banner %v", settings["bannerUrl"])
	}

	// The settings that the caller does not name are left as they are.
	if settings["themeColor"] != "#abcdef" {
		t.Fatalf("the instance lost the theme %v", settings["themeColor"])
	}
	if settings["disableRegistration"] != true {
		t.Fatalf("the instance lost the registration %v", settings["disableRegistration"])
	}
}
