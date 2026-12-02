/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// parameterPattern finds the named parameters of a query.
//
// The compiler of the queries takes the name of a parameter out of the call
// of `sqlc.arg` or of `sqlc.narg`, and it gives the field of the Go struct
// of the parameters that name. The name is written in the shape of a column
// of the schema, so that the two read alike, and the map of the renames
// carries it as well.
var parameterPattern = regexp.MustCompile(`sqlc\.(?:n?arg)\(\s*'([a-z_][a-z_0-9]*)'\s*\)`)

// parametersOf returns the names of the parameters of the queries.
//
// The names are read out of the queries of the port, and the queries are
// the only place a parameter is named: a query that names a parameter the
// map does not carry is a query whose field the compiler alone names, and
// the field would read `ThreadIds` where the tree reads `ThreadIDs`.
func parametersOf(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read the queries of the port: %w", err)
	}

	seen := map[string]bool{}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		body, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read the query %s: %w", path, err)
		}
		for _, match := range parameterPattern.FindAllStringSubmatch(string(body), -1) {
			name := match[1]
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
