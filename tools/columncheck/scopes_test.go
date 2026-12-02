/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	_ "embed"
	"os"
	"sort"
	"strings"
	"testing"
)

// The trees of the queries of testdata/scopes.sql are in the tree and are
// not read at the time of the test.
//
// The compiler of the queries writes the trees, and the compiler of the
// queries is not on every machine that runs the tests of the tree. The
// trees are therefore written down, and a test that needs a program that
// is not there is a test that does not run.
//
// The trees are made again when the version of the compiler changes:
//
//	sqlc parse --dialect postgresql tools/columncheck/testdata/scopes.sql \
//		> tools/columncheck/testdata/scopes.json
const scopeTrees = "testdata/scopes.json"

// scopeQueries is the file the trees of the scopes were made of.
const scopeQueries = "testdata/scopes.sql"

//go:embed testdata/select-id-from.sql
var selectIDFromMarker string

func TestInformationSchemaColumnsAreScoped(t *testing.T) {
	for _, tc := range []struct {
		schema, table, column string
		found, derived        bool
	}{
		{"information_schema", "tables", "table_name", true, true},
		{"information_schema", "columns", "is_generated", true, true},
		{"information_schema", "columns", "made_up", false, true},
		{"public", "tables", "table_name", false, false},
	} {
		scope := newScope(nil)
		(&analyser{}).fromItem(map[string]any{"Schemaname": tc.schema, "Relname": tc.table}, scope)
		source, ok := scope.source(tc.table)
		if !ok || source.Derived != tc.derived || source.hasColumn(tc.column, nil) != tc.found {
			t.Errorf("%s.%s.%s: source %#v, exists %v", tc.schema, tc.table, tc.column, source, ok)
		}
	}
}

// TestTheScopesOfTheShapesThatHadNoCase checks the shapes of a query whose
// scope the analyser had no case for.
//
// The three shapes are legal PostgreSQL, and each of them was a false
// finding before the scopes were the scopes of PostgreSQL:
//
//   - a set operation inside a common table expression: the arm of the set
//     operation has to see the expressions that are visible where the set
//     operation stands, and the name of an expression is not a table of
//     the schema;
//   - a recursive common table expression: the expression has to be in the
//     scope before its own query is read;
//   - a set operation inside a subquery: the arm of the set operation has
//     to see the scope of the statement that holds it, or a correlated
//     reference of the arm finds nothing.
//
// The finding of the first shape is the one that is true: the column `id`
// of the table the fixture reads is a column that the registry does not
// name.
//
// The table is the one of the fixture, and the fixture is the one of the
// test, so the test reads the table of the fixture rather than a table it
// names itself: a column that the registry names is a column the fixture
// cannot use, and the registry grows as the domains of the port are
// migrated, so a fixture that named a column of the registry would break
// with every column the port adds.
func TestTheScopesOfTheShapesThatHadNoCase(t *testing.T) {
	schema, err := loadSchema("../../schema/final.sql")
	if err != nil {
		t.Fatalf("read the schema of the instance: %v", err)
	}
	registry, err := loadRegistry("../../internal/db/sqlc/columns.go")
	if err != nil {
		t.Fatalf("read the registry of the columns: %v", err)
	}

	tree, err := os.ReadFile(scopeTrees)
	if err != nil {
		t.Fatalf("read the trees of the scopes: %v", err)
	}
	statements, err := decodeStatements(tree)
	if err != nil {
		t.Fatalf("read the statements of the trees: %v", err)
	}
	source, err := os.ReadFile(scopeQueries)
	if err != nil {
		t.Fatalf("read the queries of the scopes: %v", err)
	}
	names := queryNames(string(source))

	// The table of the fixture is a table whose identifier the registry does
	// not name, for the finding of the first shape is about such a column.
	//
	// The fixture names the table, and the test reads the name out of the
	// fixture: the registry grows as the domains of the port are migrated,
	// so a fixture that named a column of the registry would break with
	// every column the port adds.
	table := tableOfFixture(t, string(source))
	if _, ok := registry[table+".id"]; ok {
		// The registry names the column the fixture reads, and the finding
		// the first shape is about is a column the registry does not name.
		// The fixture needs another table then, and the test says so
		// rather than fails for a reason that has nothing to do with the
		// shapes it is about.
		t.Skipf("the registry names the column %s.id, and the fixture needs another table", table)
	}

	want := map[string]struct {
		// findings is the number of findings the query has.
		findings int
		// columns are the columns the findings are about.
		columns []string
	}{
		"W1UnionCte":        {findings: 1, columns: []string{table + ".id"}},
		"W2Recursive":       {findings: 0, columns: nil},
		"W3CorrelatedUnion": {findings: 0, columns: nil},
	}

	seen := make(map[string]bool, len(want))
	for _, statement := range statements {
		q := queryOf(scopeQueries, names, statement, schema)
		expected, ok := want[q.Name]
		if !ok {
			t.Errorf("the tree of %s has no expectation in the test", q.Name)
			continue
		}
		seen[q.Name] = true

		findings := checkQuery(q, registry)
		if len(findings) != expected.findings {
			t.Errorf("%s has %d findings, the test expects %d: %v",
				q.Name, len(findings), expected.findings, findings)
		}

		var columns []string
		for _, use := range q.Uses {
			if len(checkUse(q, use, registry)) == 0 {
				continue
			}
			columns = append(columns, use.Table+"."+use.Column)
		}
		sort.Strings(columns)
		if len(columns) != len(expected.columns) {
			t.Errorf("%s has the findings %v, the test expects %v",
				q.Name, columns, expected.columns)
			continue
		}
		for i, column := range columns {
			if column != expected.columns[i] {
				t.Errorf("%s has the findings %v, the test expects %v",
					q.Name, columns, expected.columns)
				break
			}
		}
	}

	for name := range want {
		if !seen[name] {
			t.Errorf("the trees of the scopes hold no statement of %s", name)
		}
	}
}

// tableOfFixture answers the name of the table the fixture reads.
//
// The fixture names the table in the query of the first shape, and the test
// reads the name out of the fixture: the registry grows as the domains of
// the port are migrated, so a test that named a table of its own would
// break with every column the port adds.
func tableOfFixture(t *testing.T, source string) string {
	t.Helper()

	// The table of the fixture is the one of the first query of it, and it
	// is named in the shape `SELECT id FROM <table>`.
	fixtureLines := strings.Split(strings.TrimSpace(selectIDFromMarker), "\n")
	marker := strings.TrimSuffix(fixtureLines[len(fixtureLines)-1], "note;")
	for _, line := range strings.Split(source, "\n") {
		at := strings.Index(line, marker)
		if at < 0 {
			continue
		}
		rest := line[at+len(marker):]
		end := strings.IndexAny(rest, ", )")
		if end < 0 {
			continue
		}
		return rest[:end]
	}

	t.Fatal("the fixture of the test names no table")
	return ""
}
