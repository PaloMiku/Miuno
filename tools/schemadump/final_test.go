//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"context"
	_ "embed"
	"os"
	"testing"

	"github.com/PaloMiku/miuno/internal/dbtest"
)

//go:embed testdata/sql/final_test/TestTheStateOfTheInstanceHoldsWhatTheMigrationsAdd-01.sql
var sqlFixturefinaltestTestTheStateOfTheInstanceHoldsWhatTheMigrationsAdd01 string

//go:embed testdata/sql/final_test/TestTheStateOfTheInstanceHoldsWhatTheMigrationsAdd-02.sql
var sqlFixturefinaltestTestTheStateOfTheInstanceHoldsWhatTheMigrationsAdd02 string

//go:embed testdata/sql/final_test/TestTheStateOfTheInstanceHoldsWhatTheMigrationsAdd-03.sql
var sqlFixturefinaltestTestTheStateOfTheInstanceHoldsWhatTheMigrationsAdd03 string

// TestMain gives the binary of this package the database of the tests.
//
// The package carries no TestMain of its own yet, and a binary that has
// none cannot be given the database: the database would be made when the
// first test asks for it and would be left behind when the binary ends.
func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// TestTheStateOfTheInstanceHoldsWhatTheMigrationsAdd checks that a
// database that ran the migrations of the port holds the tables, the index
// and the types that those migrations add.
//
// It is the evidence that the dump of the final state is a dump of the
// final state and not of the base schema: `note_edit` is made by
// migration 0019 and the base schema of the upstream backend holds no
// such table, and `drive_file_md5_user_unique` is made by migration 0006
// inside a DO block and is in no migration of the upstream backend.
//
// The types are in the base schema as well: the migration 0004 makes them
// again inside a DO block, and that block is an idempotent one, so the
// base schema and the final state hold the same types.
//
// The objects are read from the catalog of the database and not from a
// dump of it: a dump needs a client of PostgreSQL that is as new as the
// server, and the tests of the tree must not need one.
func TestTheStateOfTheInstanceHoldsWhatTheMigrationsAdd(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()

	for _, table := range []string{
		"note_edit",             // migration 0019
		"user_status",           // migration 0013
		"mastodon_filter",       // migration 0022
		"note_draft",            // migration 0044
		"notification_timeline", // migration 0003
		"user",                  // the base schema
	} {
		var exists bool
		err := pool.QueryRow(ctx, sqlFixturefinaltestTestTheStateOfTheInstanceHoldsWhatTheMigrationsAdd01, table).Scan(&exists)
		if err != nil {
			t.Fatalf("ask the catalog for the table %q: %v", table, err)
		}
		if !exists {
			t.Errorf("the schema holds no table %q", table)
		}
	}

	// The index is made by migration 0006 inside a DO block, and a catalog
	// that is not a PostgreSQL reads such a block as a string. It is the
	// object that only the final state holds.
	const index = "drive_file_md5_user_unique"
	var indexed bool
	err := pool.QueryRow(ctx, sqlFixturefinaltestTestTheStateOfTheInstanceHoldsWhatTheMigrationsAdd02, index).Scan(&indexed)
	if err != nil {
		t.Fatalf("ask the catalog for the index %q: %v", index, err)
	}
	if !indexed {
		t.Errorf("the schema holds no index %q", index)
	}

	for _, enum := range []string{
		"note_visibility_enum",
		"instance_suspensionstate_enum",
		"relay_status_enum",
	} {
		var exists bool
		err := pool.QueryRow(ctx, sqlFixturefinaltestTestTheStateOfTheInstanceHoldsWhatTheMigrationsAdd03, enum).Scan(&exists)
		if err != nil {
			t.Fatalf("ask the catalog for the type %q: %v", enum, err)
		}
		if !exists {
			t.Errorf("the schema holds no type %q", enum)
		}
	}
}
