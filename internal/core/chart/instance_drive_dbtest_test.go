//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package chart

import (
	"context"
	_ "embed"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/instance_drive_dbtest_test/TestTheDriveOfAnInstanceJoinsTheChartOfIt-01.sql
var sqlFixtureinstancedrivedbtesttestTestTheDriveOfAnInstanceJoinsTheChartOfIt01 string

//go:embed testdata/sql/instance_drive_dbtest_test/TestTheDriveOfAnInstanceJoinsTheChartOfIt-02.sql
var sqlFixtureinstancedrivedbtesttestTestTheDriveOfAnInstanceJoinsTheChartOfIt02 string

//go:embed testdata/sql/instance_drive_dbtest_test/TestTheDriveOfAnInstanceJoinsTheChartOfIt-03.sql
var sqlFixtureinstancedrivedbtesttestTestTheDriveOfAnInstanceJoinsTheChartOfIt03 string

//go:embed testdata/sql/instance_drive_dbtest_test/TestTheDriveOfAnInstanceJoinsTheChartOfIt-04.sql
var sqlFixtureinstancedrivedbtesttestTestTheDriveOfAnInstanceJoinsTheChartOfIt04 string

//go:embed testdata/sql/instance_drive_dbtest_test/TestTheDriveOfAnInstanceJoinsTheChartOfIt-05.sql
var sqlFixtureinstancedrivedbtesttestTestTheDriveOfAnInstanceJoinsTheChartOfIt05 string

// TestTheDriveOfAnInstanceJoinsTheChartOfIt checks that a file of the drive
// of an account of another instance counts into the chart of that instance:
// the file that reached the instance counts in the counters of the taking on
// of it, and the file that left it counts in the counters of the taking away
// of it.
//
// The upstream backend counts a file that was taken on into the counters of
// the taking away as well, where the counters of the taking away of the
// drive of the instance itself hold the kind of the change they count. The
// port counts a file that was taken away into the counters of the taking
// away, so the chart of an instance tells the files that left it apart from
// the ones that reached it.
//
// Source: packages/backend/src/core/chart/charts/instance.ts (updateDrive)
func TestTheDriveOfAnInstanceJoinsTheChartOfIt(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)

	// The settings another test holds in the cache of the process are taken
	// away, for the counters of the chart of an instance of the federation
	// are held against the settings of the instance.
	meta.Forget()
	defer meta.Forget()

	// The account of the instance, and one of another instance that holds
	// the file of the drive.
	if _, err := pool.Exec(ctx, sqlFixtureinstancedrivedbtesttestTestTheDriveOfAnInstanceJoinsTheChartOfIt01); err != nil {
		t.Fatalf("write the account of the instance: %v", err)
	}
	remote := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixtureinstancedrivedbtesttestTestTheDriveOfAnInstanceJoinsTheChartOfIt02, remote); err != nil {
		t.Fatalf("write the account of remote.example: %v", err)
	}

	// A file of the drive of the account of the other instance, of a size
	// the counters of the chart hold in kilobytes.
	host := "remote.example"
	file := &sqlc.DriveFile{ID: mid.AID(time.Now()), UserID: &remote, UserHost: &host, Size: 3000}

	if err := InstanceDrive(ctx, pool, file, true); err != nil {
		t.Fatalf("count the file that reached the instance: %v", err)
	}
	var totalFiles, incFiles, incUsage, decFiles, decUsage int
	if err := pool.QueryRow(ctx, sqlFixtureinstancedrivedbtesttestTestTheDriveOfAnInstanceJoinsTheChartOfIt03).
		Scan(&totalFiles, &incFiles, &incUsage, &decFiles, &decUsage); err != nil {
		t.Fatalf("read the chart of the instance: %v", err)
	}
	if totalFiles != 1 || incFiles != 1 || incUsage != 3 || decFiles != 0 || decUsage != 0 {
		t.Fatalf("the chart of the instance holds %d files, %d taken on of %d kb, %d taken away of %d kb, want 1, 1, 3, 0, 0",
			totalFiles, incFiles, incUsage, decFiles, decUsage)
	}

	// The file leaves the instance again.
	if err := InstanceDrive(ctx, pool, file, false); err != nil {
		t.Fatalf("count the file that left the instance: %v", err)
	}
	if err := pool.QueryRow(ctx, sqlFixtureinstancedrivedbtesttestTestTheDriveOfAnInstanceJoinsTheChartOfIt04).
		Scan(&totalFiles, &incFiles, &incUsage, &decFiles, &decUsage); err != nil {
		t.Fatalf("read the chart of the instance: %v", err)
	}
	// The two changes of the same period are counted into the row of the
	// period: the file counts in the counter of the taking on and in the
	// one of the taking away, and the total of the files ends where it
	// began.
	if totalFiles != 0 || incFiles != 1 || incUsage != 3 || decFiles != 1 || decUsage != 3 {
		t.Fatalf("the chart of the instance holds %d files, %d taken on of %d kb, %d taken away of %d kb, want 0, 1, 3, 1, 3",
			totalFiles, incFiles, incUsage, decFiles, decUsage)
	}

	// The file of an account of the instance counts into the drive of the
	// instance alone, and the chart of remote.example holds nothing for it.
	if err := InstanceDrive(ctx, pool, &sqlc.DriveFile{ID: mid.AID(time.Now()), UserID: ptrOf("local"), Size: 1000}, true); err != nil {
		t.Fatalf("count the file of the account of the instance: %v", err)
	}
	if err := pool.QueryRow(ctx, sqlFixtureinstancedrivedbtesttestTestTheDriveOfAnInstanceJoinsTheChartOfIt05).Scan(&totalFiles); err != nil {
		t.Fatalf("read the chart of the instance: %v", err)
	}
	if totalFiles != 0 {
		t.Fatalf("the file of the account of the instance was counted into the chart of remote.example all the same: %d files", totalFiles)
	}
}

// ptrOf answers the address of a text, so that the fields of a file of the
// drive that hold a host hold one the port reads.
func ptrOf(value string) *string {
	return &value
}
