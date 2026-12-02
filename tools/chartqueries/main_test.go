/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDefinitionsDescribeTablesAndGrouping(t *testing.T) {
	source := []byte(`package chart
var (
  Notes = &Definition{Name: "notes"}
  PerUser = &Definition{Name: "per_user", Grouped: true}
)
`)
	got, err := definitions(source)
	if err != nil {
		t.Fatal(err)
	}
	want := []definition{{GoName: "Notes", Name: "notes"}, {GoName: "PerUser", Name: "per_user", Grouped: true}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("definitions = %#v, want %#v", got, want)
	}
}

func TestCheckDetectsStaleGeneratedFiles(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"internal/core/chart", "sql", "tools/chartqueries"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"claims.sql.tmpl", "claims.go.tmpl"} {
		content, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "tools/chartqueries", name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "internal/core/chart/definitions.go"), []byte(`package chart
var Notes = &Definition{Name: "notes"}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	if err := run(nil); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-check"}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"sql/chart-claims.sql", "internal/core/chart/claims_generated.go"} {
		original, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("stale"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := run([]string{"-check"}); err == nil {
			t.Fatalf("check accepted stale %s", path)
		}
		if err := os.WriteFile(path, original, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDefinitionsRejectDuplicateTableNames(t *testing.T) {
	source := []byte(`package chart
var (
  First = &Definition{Name: "notes"}
  Second = &Definition{Name: "notes"}
)
`)
	if _, err := definitions(source); err == nil {
		t.Fatal("duplicate table names were accepted")
	}
}
