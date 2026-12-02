/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 *
 * Command sqlcconfig writes the configuration of the compiler of the
 * queries of the port.
 *
 * The configuration carries a map of the columns whose Go name differs
 * from the name the compiler would give them, and that map is written
 * out of the schema: the names are the ones of the rule of the naming,
 * and the rule is checked against the names the tree had. A map written
 * by hand would rot the day a column is added.
 *
 * Usage:
 *   go run ./tools/sqlcconfig -schema schema/final.sql -out sqlc.yaml
 */
package main

import (
	"flag"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
)

func main() {
	schema := flag.String("schema", "schema/final.sql", "path of the schema of the instance")
	queries := flag.String("queries", "sql", "directory of the queries of the port")
	out := flag.String("out", "sqlc.yaml", "path of the configuration to write")
	flag.Parse()

	columns, err := columnsOf(*schema)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sqlcconfig: %v\n", err)
		os.Exit(1)
	}

	parameters, err := parametersOf(*queries)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sqlcconfig: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(*out, []byte(configuration(columns, parameters)), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "sqlcconfig: write %s: %v\n", *out, err)
		os.Exit(1)
	}
}

// tablePattern finds the tables of the schema.
//
// The `s` flag matters: the body of a table spans many lines, and a `.`
// that does not match a newline cannot cross a line, so the pattern would
// find no table at all.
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
	regexp.MustCompile(`(?i)^(UNIQUE(\s+NULLS\s+NOT\s+DISTINCT)?|CHECK)\s*\(`),
	// `EXCLUDE USING gist (...)`.
	regexp.MustCompile(`(?i)^EXCLUDE\s+(USING\b|\()`),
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

// columnsOf returns the names of the columns of the schema.
func columnsOf(path string) ([]string, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	var out []string
	for _, table := range tablePattern.FindAllStringSubmatch(string(body), -1) {
		for _, line := range strings.Split(table[2], "\n") {
			text := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), ","))
			if text == "" || isConstraintClause(text) {
				continue
			}
			match := columnPattern.FindStringSubmatch(text)
			if match == nil {
				continue
			}
			name := strings.Trim(match[1], `"`)
			if seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// configuration returns the configuration of the compiler of the queries.
//
// The map of the renames carries the columns and the parameters of the
// queries: the compiler of the queries gives a parameter the name it was
// given, and the names of the tree follow the Go convention of writing the
// abbreviations in upper case, so a parameter named `thread_ids` has to be
// renamed as well.
func configuration(columns []string, parameters []string) string {
	var b strings.Builder
	b.WriteString("# SPDX-FileCopyrightText: misskey-go contributors\n")
	b.WriteString("# SPDX-License-Identifier: AGPL-3.0-only\n")
	b.WriteString("#\n")
	b.WriteString("# Generated by `go run ./tools/sqlcconfig`; do not edit by hand.\n")
	b.WriteString("#\n")
	b.WriteString("# The rename map below carries every column whose Go name differs\n")
	b.WriteString("# from the name the compiler would give it. The names follow the Go\n")
	b.WriteString("# convention of writing the abbreviations in upper case.\n")
	b.WriteString("#\n")
	b.WriteString("# The map carries the parameters of the queries as well: the compiler\n")
	b.WriteString("# gives a parameter the name it was given, and the name of a\n")
	b.WriteString("# parameter follows the same convention as the name of a column.\n")
	b.WriteString("version: \"2\"\n")
	b.WriteString("sql:\n")
	b.WriteString("  - engine: \"postgresql\"\n")
	b.WriteString("    schema: \"schema/final.sql\"\n")
	b.WriteString("    queries: \"sql\"\n")
	b.WriteString("    gen:\n")
	b.WriteString("      go:\n")
	b.WriteString("        package: \"sqlc\"\n")
	b.WriteString("        out: \"internal/db/sqlc\"\n")
	b.WriteString("        sql_package: \"pgx/v5\"\n")
	b.WriteString("        emit_pointers_for_null_types: true\n")
	b.WriteString("        emit_interface: true\n")
	b.WriteString("        emit_db_tags: false\n")
	b.WriteString("        emit_json_tags: false\n")
	b.WriteString("        emit_exact_table_names: true\n")
	b.WriteString("        omit_unused_structs: false\n")
	b.WriteString("        emit_empty_slices: true\n")
	b.WriteString("        emit_enum_valid_method: true\n")
	b.WriteString("        emit_all_enum_values: true\n")
	b.WriteString("        emit_sql_as_comment: true\n")
	b.WriteString("        query_parameter_limit: 1\n")
	b.WriteString("        rename:\n")
	written := make(map[string]bool, len(columns)+len(parameters))
	for _, column := range columns {
		name := GoName(column)
		if name == DefaultName(column) {
			continue
		}
		// The key is quoted: the schema has a column named `on`, and a
		// bare `on` is a boolean in the YAML of the older parsers.
		fmt.Fprintf(&b, "          %q: %s\n", column, name)
		written[column] = true
	}
	for _, parameter := range parameters {
		// A parameter may have the name of a column, and the map of the
		// renames holds every name once: the compiler of the queries reads
		// the map as one map, and a name that is in it twice is a map the
		// compiler refuses to read.
		if written[parameter] {
			continue
		}
		name := GoName(parameter)
		if name == DefaultName(parameter) {
			continue
		}
		fmt.Fprintf(&b, "          %q: %s\n", parameter, name)
		written[parameter] = true
	}
	return b.String()
}
