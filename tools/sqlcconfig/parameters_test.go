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

// parameterQueryFixture is the fixture of the parameters the extractor is held to.
//
//go:embed testdata/parameter-query-fixture.sql
var parameterQueryFixture string

// TestParametersOfReadsQueryNames checks that the extractor sees the names of the
// parameters of the queries.
//
// The names are read out of the queries, and a query is the only place a parameter
// is named: a parameter the map of the renames does not carry is a parameter whose
// field the compiler alone names, and the field would read `ThreadIds` where the
// tree reads `ThreadIDs`.
func TestParametersOfReadsQueryNames(t *testing.T) {
	parameters, err := parametersOf("../../sql")
	if err != nil {
		t.Fatalf("read the queries of the port: %v", err)
	}

	for _, want := range []string{"id", "key", "scope", "domain", "user_id", "updated_at", "value"} {
		if !slices.Contains(parameters, want) {
			t.Errorf("the queries of the port name no parameter %q", want)
		}
	}
	if len(parameters) == 0 {
		t.Fatal("the queries of the port name no parameter at all")
	}
	t.Logf("%d parameters of the queries of the port are found", len(parameters))
}

// TestParametersOfReadsBothKinds checks that the extractor reads the parameter that
// may be nothing as well as the one that may not.
//
// The two are written with different calls, and a name written with `sqlc.narg` is a
// name like any other.
func TestParametersOfReadsBothKinds(t *testing.T) {
	dir := t.TempDir()
	body := parameterQueryFixture
	if err := os.WriteFile(filepath.Join(dir, "fixture.sql"), []byte(body), 0o644); err != nil {
		t.Fatalf("write the fixture: %v", err)
	}

	parameters, err := parametersOf(dir)
	if err != nil {
		t.Fatalf("read the fixture: %v", err)
	}

	want := []string{"domain", "user_id"}
	if !slices.Equal(parameters, want) {
		t.Errorf("the fixture names the parameters %v, the extractor found %v", want, parameters)
	}
}

// TestParameterNamesFollowColumnRule checks that the rule of the naming writes the
// names of the parameters the way it writes the names of the columns.
//
// A parameter is named in the shape of a column of the schema, so the two read
// alike, and the map of the renames carries the two under one rule.
func TestParameterNamesFollowColumnRule(t *testing.T) {
	cases := map[string]string{
		"thread_ids": "ThreadIDs",
		"user_id":    "UserID",
		"note_ids":   "NoteIDs",
		"since_id":   "SinceID",
		"updated_at": "UpdatedAt",
		"id":         "ID",
		"key":        "Key",
	}
	for parameter, want := range cases {
		if got := GoName(parameter); got != want {
			t.Errorf("the parameter %q is named %q by the rule and %q by the tree", parameter, got, want)
		}
	}
}
