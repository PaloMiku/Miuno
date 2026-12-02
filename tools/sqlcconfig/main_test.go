/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	_ "embed"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// schemaOfTheInstance is the schema the tool reads by default, relative to the
// package of the tool.
const schemaOfTheInstance = "../../schema/final.sql"

// columnSchemaFixture is the fixture of the columns the extractor is held to.
//
//go:embed testdata/column-schema-fixture.sql
var columnSchemaFixture string

// TestColumnsOfFindsEveryColumn checks that the extractor sees every column of the
// schema of the instance.
//
// The extractor is authoritative about the names of the columns: the map of the
// renames is written out of it, so a column it does not see is a column whose Go
// name the compiler alone decides. The count is a fact about the committed schema,
// and a change of the schema has to change it on purpose.
func TestColumnsOfFindsEveryColumn(t *testing.T) {
	columns, err := columnsOf(schemaOfTheInstance)
	if err != nil {
		t.Fatalf("read the schema of the instance: %v", err)
	}

	const want = 695
	if len(columns) != want {
		t.Errorf("the schema of the instance holds %d columns, the extractor found %d", want, len(columns))
	}
	t.Logf("%d columns of the schema of the instance are found", len(columns))
}

// TestColumnsOfFindsConstraintKeywordColumns checks that a column whose name begins
// with the letters of a constraint keyword is a column and not a clause.
//
// The charts of the upstream have seven of them, named `unique_temp___read` and the
// like. A filter that tested the letters of the keyword alone dropped them without
// a word, and the map of the renames did not carry them.
func TestColumnsOfFindsConstraintKeywordColumns(t *testing.T) {
	columns, err := columnsOf(schemaOfTheInstance)
	if err != nil {
		t.Fatalf("read the schema of the instance: %v", err)
	}

	want := []string{
		"unique_temp___local_users",
		"unique_temp___read",
		"unique_temp___remote_users",
		"unique_temp___stalled",
		"unique_temp___upv_user",
		"unique_temp___upv_visitor",
		"unique_temp___write",
	}
	for _, column := range want {
		if !slices.Contains(columns, column) {
			t.Errorf("the column %q of the schema of the instance is not found", column)
		}
	}
}

// TestColumnsOfTellsClauseFromColumn checks that the extractor tells a clause of a
// constraint from the definition of a column.
//
// The two are told apart by the shape of the line and not by the letters that begin
// it: a clause is a keyword and then the shape of the clause, and a column is a name
// and then its type.
func TestColumnsOfTellsClauseFromColumn(t *testing.T) {
	body := columnSchemaFixture
	path := filepath.Join(t.TempDir(), "fixture.sql")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write the fixture: %v", err)
	}

	columns, err := columnsOf(path)
	if err != nil {
		t.Fatalf("read the fixture: %v", err)
	}

	want := []string{
		"checkSum",
		"constraint",
		"exclude",
		"id",
		"primaryKey",
		"uniqueId",
		"unique_temp___read",
		"uniques",
	}
	if !slices.Equal(columns, want) {
		t.Errorf("the fixture holds the columns %v, the extractor found %v", want, columns)
	}
}
