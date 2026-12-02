//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package meta

import (
	"context"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

// TestTheSettingsAreHeldInTheProcessUntilAWriteTakesThemAway checks that the
// settings the process read once are the ones every call of the process
// reads within the window, and that a write of the settings makes the next
// read see the write.
func TestTheSettingsAreHeldInTheProcessUntilAWriteTakesThemAway(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	if _, err := queries.MetaCreate(ctx); err != nil {
		t.Fatalf("write the settings of the instance: %v", err)
	}

	Forget()
	first, err := Load(ctx, pool)
	if err != nil {
		t.Fatalf("read the settings of the instance: %v", err)
	}

	second, err := Load(ctx, pool)
	if err != nil {
		t.Fatalf("read the settings of the instance again: %v", err)
	}
	if first != second {
		t.Fatal("the second read went to the row although the settings were in the memory of the process")
	}

	if err := UpdateAdmin(ctx, queries, map[string]any{"bannerUrl": "https://example.test/other.png"}); err != nil {
		t.Fatalf("write the settings of the instance: %v", err)
	}

	third, err := Load(ctx, pool)
	if err != nil {
		t.Fatalf("read the settings of the instance after the write: %v", err)
	}
	if third == second {
		t.Fatal("the read after the write came out of the memory the write took away")
	}
	if third.BannerURL == nil || *third.BannerURL != "https://example.test/other.png" {
		t.Fatalf("the instance holds the banner %v, want the one the write named", third.BannerURL)
	}
}

// TestTheSettingsOfTheMemoryPassWhenTheirTimeIsUp checks that the settings
// in the memory of the process end when their window ends, so that a window
// that passed reads the row of the settings again.
func TestTheSettingsOfTheMemoryPassWhenTheirTimeIsUp(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	if _, err := queries.MetaCreate(ctx); err != nil {
		t.Fatalf("write the settings of the instance: %v", err)
	}

	Forget()
	frozen := time.Unix(1700000000, 0)
	metaCacheNow = func() time.Time { return frozen }
	t.Cleanup(func() { metaCacheNow = time.Now })

	held, err := Load(ctx, pool)
	if err != nil {
		t.Fatalf("read the settings of the instance: %v", err)
	}

	// The window passes without a write: the next read reads the row again.
	metaCacheNow = func() time.Time { return frozen.Add(metaCacheTTL + time.Second) }

	passed, err := Load(ctx, pool)
	if err != nil {
		t.Fatalf("read the settings after the window passed: %v", err)
	}
	if passed == held {
		t.Fatal("the read came out of a memory whose window had passed")
	}
}
