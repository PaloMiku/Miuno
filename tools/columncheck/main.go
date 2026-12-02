/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 *
 * Command columncheck checks the registry of the meaning of the columns.
 *
 * The registry of the columns says what a column of the schema means. Two
 * things have to hold: every column it names has to exist, and every column
 * a query reads has to be written down.
 *
 * The first is the drift of the registry: a column that was renamed leaves
 * a registry that names a column that is not there.
 *
 * The second is the silence of the registry: a column that was added and
 * read by a query has no meaning written down, and a null that means
 * something is a rule of the code.
 *
 * The queries are read through the compiler of the queries: `sqlc parse`
 * writes the tree of a statement, and the tree says which columns the
 * statement names and which tables it names them on. The tree is read
 * instead of the text of the queries, because the text of a query says
 * nothing about the table a column belongs to, and the table is what the
 * registry is keyed by.
 *
 * Usage:
 *   go run ./tools/columncheck
 */
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
)

func main() {
	registryPath := flag.String("registry", "internal/db/sqlc/columns.go", "path of the registry of the meaning of the columns")
	schemaPath := flag.String("schema", "schema/final.sql", "path of the schema of the instance")
	queriesDir := flag.String("queries", "sql", "directory of the queries of the port")
	compilerPath := flag.String("sqlc", "", "path of the compiler of the queries")
	compilerVersion := flag.String("sqlc-version", "", "version of the compiler of the queries that the gate is written for")
	flag.Parse()

	registry, err := loadRegistry(*registryPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "columncheck: %v\n", err)
		os.Exit(1)
	}

	schema, err := loadSchema(*schemaPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "columncheck: %v\n", err)
		os.Exit(1)
	}

	compiler, err := findCompiler(*compilerPath, *compilerVersion)
	if err != nil {
		fmt.Fprintf(os.Stderr, "columncheck: %v\n", err)
		os.Exit(1)
	}

	queries, err := loadQueries(*queriesDir, compiler, schema)
	if err != nil {
		fmt.Fprintf(os.Stderr, "columncheck: %v\n", err)
		os.Exit(1)
	}

	var findings []string

	// The drift of the registry: a registry that names a column the
	// schema does not have is a registry that describes a schema that is
	// not the one of the instance.
	for _, key := range sortedKeys(registry) {
		entry := registry[key]
		columns, ok := schema[entry.Table]
		if !ok {
			findings = append(findings, fmt.Sprintf(
				"the registry names the column %s, and the schema of the instance has no table %s",
				key, entry.Table))
			continue
		}
		if !columns[entry.Column] {
			findings = append(findings, fmt.Sprintf(
				"the registry names the column %s, and the table %s of the schema of the instance has no such column",
				key, entry.Table))
		}
	}

	// The silence of the registry: a column that a query reads and that
	// the registry does not name is a column whose meaning nobody wrote
	// down.
	for _, q := range queries {
		findings = append(findings, checkQuery(q, registry)...)
	}

	if len(findings) > 0 {
		for _, finding := range findings {
			fmt.Fprintf(os.Stderr, "columncheck: %s\n", finding)
		}
		fmt.Fprintf(os.Stderr, "columncheck: %d findings\n", len(findings))
		os.Exit(1)
	}

	fmt.Printf("columncheck: the registry names %d columns and the %d queries of the port agree with them\n",
		len(registry), len(queries))
}

// sortedKeys returns the keys of the registry in the order of the alphabet.
//
// The findings are read by a person, and a person reads them in an order
// rather than in the order of a map.
func sortedKeys(registry map[string]registryEntry) []string {
	keys := make([]string, 0, len(registry))
	for key := range registry {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
