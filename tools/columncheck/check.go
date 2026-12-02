/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"fmt"
	"sort"
	"strings"
)

// checkQuery returns the findings of a query.
//
// The query and the schema have to agree before the registry and the query
// do: a query that names a table or a column the schema does not have is
// a query that cannot run, and the registry has nothing to say about it.
//
// The findings are sorted: the analyser walks the tree of a statement in the
// order of a map of Go, and that order is not the same from one run to the
// next. A log that changes from one run to the next is a log that nobody
// can read twice, and the gate of the tree is read by people.
func checkQuery(q query, registry map[string]registryEntry) []string {
	type finding struct {
		// table is the table the finding is about.
		table string
		// column is the column the finding is about.
		column string
		// text is the finding itself.
		text string
	}

	var findings []finding
	for _, use := range q.Uses {
		for _, text := range checkUse(q, use, registry) {
			findings = append(findings, finding{table: use.Table, column: use.Column, text: text})
		}
	}
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].table != findings[j].table {
			return findings[i].table < findings[j].table
		}
		if findings[i].column != findings[j].column {
			return findings[i].column < findings[j].column
		}
		return findings[i].text < findings[j].text
	})

	texts := make([]string, 0, len(findings))
	for _, finding := range findings {
		texts = append(texts, finding.text)
	}
	return texts
}

// checkUse returns the findings of a column that a query names.
//
// The column has to be a column of the schema, and the registry has to
// name it: a column that a query reads and that no registry names is a
// column whose null means nothing.
//
// The two are two findings and not one, because they are two faults: a
// column that the schema does not have is a fault of the schema, and a
// column that the registry does not name is a fault of the registry.
func checkUse(q query, use columnUse, registry map[string]registryEntry) []string {
	switch {
	case use.Ambiguous:
		return []string{fmt.Sprintf(
			"the query %s of %s %s the column %s, and the tables %s of the query both have it",
			q.Name, q.File, use.Verb, use.Column, strings.Join(use.Tables, ", "))}
	case use.Missing:
		return []string{fmt.Sprintf(
			"the query %s of %s %s the column %s of %s, and it has no such column",
			q.Name, q.File, use.Verb, use.Column, use.Alias)}
	case !use.Found:
		findings := []string{fmt.Sprintf(
			"the query %s of %s %s the column %s, and none of the tables %s of the query has such a column",
			q.Name, q.File, use.Verb, use.Column, strings.Join(use.Tables, ", "))}
		if !registryNames(use.Tables, use.Column, registry) {
			findings = append(findings, fmt.Sprintf(
				"the query %s of %s %s the column %s, and the registry names no column %s of the tables %s of the query",
				q.Name, q.File, use.Verb, use.Column, use.Column, strings.Join(use.Tables, ", ")))
		}
		return findings
	case use.Derived:
		// The columns of a subquery and of a common table expression are
		// the columns of the queries they hold, and the registry is about
		// the columns of the schema.
		return nil
	default:
		if _, ok := registry[use.Table+"."+use.Column]; !ok {
			return []string{fmt.Sprintf(
				"the query %s of %s %s the column %s of the table %s, and the registry does not name it",
				q.Name, q.File, use.Verb, use.Column, use.Table)}
		}
		return nil
	}
}

// registryNames answers whether the registry names a column of one of the
// tables of a query.
//
// The registry names the columns of the schema, and a column that the
// schema does not have is a column the registry cannot name. The answer is
// therefore about the tables of the query and not about the column alone.
func registryNames(tables []string, column string, registry map[string]registryEntry) bool {
	for _, table := range tables {
		if _, ok := registry[table+"."+column]; ok {
			return true
		}
	}
	return false
}
