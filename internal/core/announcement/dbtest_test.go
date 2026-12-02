//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package announcement_test

import (
	"context"
	_ "embed"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/announcement"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/jackc/pgx/v5/pgtype"
)

//go:embed testdata/sql/dbtest_test/TestThePictureOfAnAnnouncementIsTakenAway-01.sql
var sqlFixturedbtesttestTestThePictureOfAnAnnouncementIsTakenAway01 string

//go:embed testdata/sql/dbtest_test/TestThePictureOfAnAnnouncementIsTakenAway-02.sql
var sqlFixturedbtesttestTestThePictureOfAnAnnouncementIsTakenAway02 string

//go:embed testdata/sql/dbtest_test/TestTheMomentOfTheArchiveOfAnAnnouncementIsTakenAway-01.sql
var sqlFixturedbtesttestTestTheMomentOfTheArchiveOfAnAnnouncementIsTakenAway01 string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// TestThePictureOfAnAnnouncementIsTakenAway proves that the picture of an
// announcement may be taken away.
//
// The upstream backend writes the picture of an announcement every time it
// changes, and an empty picture is no picture: a caller that takes the
// picture away names it as nothing, and the row holds no picture after it.
func TestThePictureOfAnAnnouncementIsTakenAway(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	service := announcement.NewService(pool, queries, &config.Config{})

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestThePictureOfAnAnnouncementIsTakenAway01,
		id); err != nil {
		t.Fatalf("write the announcement: %v", err)
	}

	after, err := service.Update(ctx, id, map[string]any{
		"imageUrl": nil,
	})
	if err != nil {
		t.Fatalf("take the picture of the announcement away: %v", err)
	}
	if after.ImageURL != nil {
		t.Fatalf("the announcement still holds the picture %q", *after.ImageURL)
	}

	// The picture that is named is written, and the one that is not named
	// stays as the row holds it.
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestThePictureOfAnAnnouncementIsTakenAway02, id); err != nil {
		t.Fatalf("write the picture of the announcement back: %v", err)
	}

	after, err = service.Update(ctx, id, map[string]any{"title": "another title"})
	if err != nil {
		t.Fatalf("change the title of the announcement: %v", err)
	}
	if after.ImageURL == nil {
		t.Fatal("the announcement lost the picture it was not asked to lose")
	}
	if after.Title != "another title" {
		t.Fatalf("the announcement holds the title %q", after.Title)
	}
}

// TestTheMomentOfTheArchiveOfAnAnnouncementIsTakenAway proves that the
// moment of the archive of an announcement may be taken away.
//
// The moment of the archive is nullable in the upstream schema, and an
// announcement that never archives holds no moment of the archive.
func TestTheMomentOfTheArchiveOfAnAnnouncementIsTakenAway(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	service := announcement.NewService(pool, queries, &config.Config{})

	id := mid.AID(time.Now())
	moment := time.Now().Add(48 * time.Hour)
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestTestTheMomentOfTheArchiveOfAnAnnouncementIsTakenAway01,
		id, moment); err != nil {
		t.Fatalf("write the announcement: %v", err)
	}

	after, err := service.Update(ctx, id, map[string]any{
		"autoArchiveAt": pgtype.Timestamptz{},
	})
	if err != nil {
		t.Fatalf("take the moment of the archive away: %v", err)
	}
	if after.AutoArchiveAt.Valid {
		t.Fatalf("the announcement still holds the moment of the archive %v", after.AutoArchiveAt.Time)
	}
}
