/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// tablePattern finds the tables of the schema.
//
// The `s` flag matters: the body of a table spans many lines, and a `.`
// that does not match a newline cannot cross a line, so the pattern would
// find no table at all.
//
// The pattern is the one of the tool that writes the configuration of the
// compiler of the queries: both read the same file, and a dump of a schema
// of PostgreSQL has one shape.
var tablePattern = regexp.MustCompile(`(?s)CREATE TABLE public\.("?[\w]+"?) \((.*?)\n\);`)

// columnPattern finds the columns of a table.
//
// A column may begin with an underscore: the charts of the upstream
// backend have columns named `___registeredWithinWeek` and the like.
var columnPattern = regexp.MustCompile(`^\s*("?[A-Za-z_][\w]*"?)\s+\S`)

// constraintClauses holds the shapes of the clauses of a constraint that a
// dump writes inside the body of a table.
//
// A clause is a keyword and then the shape of the clause: the name of the
// constraint and the keyword of its kind, a parenthesis with the columns of
// it, the word `KEY` or the word `USING`. A column definition is a name
// and then the type of the column, and a type is none of these.
//
// The keyword is therefore matched as a whole word and not as the letters
// that begin it, so that the column `unique_temp___read` is a column and
// the clause `UNIQUE (...)` is a clause. A column whose name is one of the
// keywords is written in quotes by a dump, because the keywords are
// reserved, and a quoted name is not the keyword.
var constraintClauses = []*regexp.Regexp{
	// `CONSTRAINT "name" PRIMARY KEY (...)` and the other kinds of it.
	regexp.MustCompile(`(?i)^CONSTRAINT\s+\S+\s+(PRIMARY\s+KEY|UNIQUE|CHECK|FOREIGN\s+KEY|EXCLUDE)\b`),
	// `PRIMARY KEY (...)` and `FOREIGN KEY (...)`.
	regexp.MustCompile(`(?i)^(PRIMARY|FOREIGN)\s+KEY\b`),
	// `UNIQUE (...)`, `UNIQUE NULLS NOT DISTINCT (...)` and `CHECK (...)`.
	regexp.MustCompile(`(?i)^UNIQUE(\s+NULLS\s+NOT\s+DISTINCT)?\s*\(`),
	// `EXCLUDE USING gist (...)`.
	regexp.MustCompile(`(?i)^EXCLUDE\s+(USING\b|\()`),
}

// loadSchema reads the tables and the columns of the schema of the instance.
//
// The schema of the instance is a file that a dump of a database writes, and
// the tool reads it the way the tool that writes the configuration of the
// compiler of the queries reads it: the body of a table is the text between
// the parenthesis of the table and the parenthesis that closes it.
func loadSchema(path string) (map[string]map[string]bool, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	schema := map[string]map[string]bool{}
	for _, table := range tablePattern.FindAllStringSubmatch(string(body), -1) {
		name := strings.Trim(table[1], `"`)
		columns := map[string]bool{}
		for _, line := range strings.Split(table[2], "\n") {
			text := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), ","))
			if text == "" || isConstraintClause(text) {
				continue
			}
			match := columnPattern.FindStringSubmatch(text)
			if match == nil {
				continue
			}
			columns[strings.Trim(match[1], `"`)] = true
		}
		schema[name] = columns
	}

	if len(schema) == 0 {
		return nil, fmt.Errorf("%s holds no table", path)
	}
	return schema, nil
}

// isConstraintClause reports whether the line of the body of a table is a
// clause of a constraint rather than the definition of a column.
func isConstraintClause(text string) bool {
	for _, clause := range constraintClauses {
		if clause.MatchString(text) {
			return true
		}
	}
	return false
}
