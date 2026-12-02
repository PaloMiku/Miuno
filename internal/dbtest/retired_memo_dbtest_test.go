//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package dbtest_test

import (
	"context"
	_ "embed"
	"os"
	"testing"

	"github.com/PaloMiku/miuno/internal/dbtest"
)

//go:embed testdata/sql/retired_memo_dbtest_test/TestRemovedMemoMigrationPreservesOtherRegistryEntries-01.sql
var sqlFixtureretiredmemodbtesttestTestRemovedMemoMigrationPreservesOtherRegistryEntries01 string

//go:embed testdata/sql/retired_memo_dbtest_test/TestRemovedMemoMigrationPreservesOtherRegistryEntries-02.sql
var sqlFixtureretiredmemodbtesttestTestRemovedMemoMigrationPreservesOtherRegistryEntries02 string

//go:embed testdata/sql/retired_memo_dbtest_test/TestRetiredFeatureMigrationKeepsNotesAndAccounts-01.sql
var sqlFixtureretiredmemodbtesttestTestRetiredFeatureMigrationKeepsNotesAndAccounts01 string

//go:embed testdata/sql/retired_memo_dbtest_test/TestRetiredFeatureMigrationKeepsNotesAndAccounts-02.sql
var sqlFixtureretiredmemodbtesttestTestRetiredFeatureMigrationKeepsNotesAndAccounts02 string

//go:embed testdata/sql/retired_memo_dbtest_test/TestRetiredFeatureMigrationKeepsNotesAndAccounts-03.sql
var sqlFixtureretiredmemodbtesttestTestRetiredFeatureMigrationKeepsNotesAndAccounts03 string

//go:embed testdata/sql/retired_memo_dbtest_test/TestRetiredFeatureMigrationKeepsNotesAndAccounts-04.sql
var sqlFixtureretiredmemodbtesttestTestRetiredFeatureMigrationKeepsNotesAndAccounts04 string

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

func TestRemovedMemoMigrationPreservesOtherRegistryEntries(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	_, err := pool.Exec(ctx, sqlFixtureretiredmemodbtesttestTestRemovedMemoMigrationPreservesOtherRegistryEntries01)
	if err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("testdata/migrations/0036_remove_memo_widget.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	var removed, kept int
	if err = pool.QueryRow(ctx, sqlFixtureretiredmemodbtesttestTestRemovedMemoMigrationPreservesOtherRegistryEntries02).Scan(&removed, &kept); err != nil {
		t.Fatal(err)
	}
	if removed != 0 || kept != 2 {
		t.Fatalf("migration left %d memo entries and %d unrelated entries", removed, kept)
	}
}

func TestRetiredFeatureMigrationKeepsNotesAndAccounts(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, sqlFixtureretiredmemodbtesttestTestRetiredFeatureMigrationKeepsNotesAndAccounts01)
	if err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("testdata/migrations/0037_remove_retired_features.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	var retired int
	if err := tx.QueryRow(ctx, sqlFixtureretiredmemodbtesttestTestRetiredFeatureMigrationKeepsNotesAndAccounts02).Scan(&retired); err != nil || retired != 0 {
		t.Fatalf("remaining retired tables: %d, error: %v", retired, err)
	}
	var text string
	if err := tx.QueryRow(ctx, sqlFixtureretiredmemodbtesttestTestRetiredFeatureMigrationKeepsNotesAndAccounts03).Scan(&text); err != nil || text != "kept" {
		t.Fatalf("ordinary note %q, error: %v", text, err)
	}
	var keptPolicies bool
	if err := tx.QueryRow(ctx, sqlFixtureretiredmemodbtesttestTestRetiredFeatureMigrationKeepsNotesAndAccounts04).Scan(&keptPolicies); err != nil || !keptPolicies {
		t.Fatalf("unrelated policies preserved: %v, error: %v", keptPolicies, err)
	}
}
