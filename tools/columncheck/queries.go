/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// query is one query of the port.
type query struct {
	// File is the file the query is written in.
	File string
	// Name is the name of the query.
	Name string
	// Uses are the columns the query names.
	Uses []columnUse
}

// columnRef is a column that a query names.
type columnRef struct {
	// Qualifier is the table or the alias the column is named on, and it
	// is empty when the query names the column without one.
	Qualifier string
	// Name is the name of the column.
	Name string
	// Star tells that the query asks for every column of the table.
	Star bool
}

// compiler is the compiler of the queries of the port.
type compiler struct {
	// path is the path of the program.
	path string
}

// versionPattern finds the version of the compiler in what it says about
// itself.
var versionPattern = regexp.MustCompile(`v[0-9]+\.[0-9]+\.[0-9]+`)

// findCompiler finds the compiler of the queries.
//
// The gate is written for one version of the compiler: a compiler of
// another version parses the queries another way, and the findings of the
// check would be findings about a compiler that the gate does not name. A
// compiler that is not on the machine is a failure and not a skip, because
// a skipped check must never be reported as a passing gate.
func findCompiler(path, version string) (*compiler, error) {
	if path == "" {
		found, err := exec.LookPath("sqlc")
		if err == nil {
			path = found
		} else {
			home, homeErr := goPath()
			if homeErr != nil {
				return nil, fmt.Errorf("the compiler of the queries is not on the PATH: %w", err)
			}
			candidate := filepath.Join(home, "bin", "sqlc")
			if _, statErr := os.Stat(candidate); statErr != nil {
				return nil, fmt.Errorf("the compiler of the queries is neither on the PATH nor in %s: %w", candidate, err)
			}
			path = candidate
		}
	}

	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("the compiler of the queries is not there: %w", err)
	}

	if version != "" {
		installed, err := compilerVersion(path)
		if err != nil {
			return nil, err
		}
		if installed != version {
			return nil, fmt.Errorf("the gate is written for sqlc %s, and the machine has %s", version, installed)
		}
	}

	return &compiler{path: path}, nil
}

// goPath answers the directory of the modules of the machine.
func goPath() (string, error) {
	out, err := exec.Command("go", "env", "GOPATH").Output()
	if err != nil {
		return "", fmt.Errorf("read the GOPATH of the machine: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// compilerVersion answers the version of the compiler.
func compilerVersion(path string) (string, error) {
	out, err := exec.Command(path, "version").Output()
	if err != nil {
		return "", fmt.Errorf("read the version of %s: %w", path, err)
	}
	version := versionPattern.FindString(string(out))
	if version == "" {
		return "", fmt.Errorf("%s says no version of itself", path)
	}
	return version, nil
}

// parse writes the tree of the statements of a file of queries.
//
// The compiler parses the file and writes the tree of every statement of
// it, one after the other. The tree says which columns the statement names
// and which tables it names them on, which the text of the statement does
// not say.
func (c *compiler) parse(path string) ([]byte, error) {
	command := exec.Command(c.path, "parse", "--dialect", "postgresql", path)
	var out bytes.Buffer
	var errOut bytes.Buffer
	command.Stdout = &out
	command.Stderr = &errOut
	if err := command.Run(); err != nil {
		return nil, fmt.Errorf("%s: the compiler of the queries does not read %s: %w: %s",
			c.path, path, err, strings.TrimSpace(errOut.String()))
	}
	return out.Bytes(), nil
}

// loadQueries reads the queries of the port.
func loadQueries(dir string, compiler *compiler, schema map[string]map[string]bool) ([]query, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read the directory of the queries %s: %w", dir, err)
	}

	var queries []query
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		found, err := loadQuery(path, compiler, schema)
		if err != nil {
			return nil, err
		}
		queries = append(queries, found...)
	}
	return queries, nil
}

// loadQuery reads the queries of one file.
func loadQuery(path string, compiler *compiler, schema map[string]map[string]bool) ([]query, error) {
	source, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	tree, err := compiler.parse(path)
	if err != nil {
		return nil, err
	}
	statements, err := decodeStatements(tree)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	names := queryNames(string(source))
	queries := make([]query, 0, len(statements))
	for _, statement := range statements {
		queries = append(queries, queryOf(path, names, statement, schema))
	}
	return queries, nil
}

// statement is one statement of a tree that the compiler writes.
type statement struct {
	// Tree is the tree of the statement.
	Tree map[string]any
	// Location is the place of the statement in the file.
	Location int
	// Length is the length of the statement in the file.
	Length int
}

// decodeStatements reads the statements of a tree.
//
// The compiler writes the tree of every statement of a file one after the
// other, and the trees are not one document: the reader takes them one by
// one.
//
// The place and the length of a statement are the place of the comment
// that names it and the end of the statement: the compiler counts the
// comments that stand above a statement as a part of it, because the name
// of a query is in one of them.
func decodeStatements(tree []byte) ([]statement, error) {
	decoder := json.NewDecoder(bytes.NewReader(tree))
	var statements []statement
	for {
		var raw struct {
			Stmt         map[string]any `json:"Stmt"`
			StmtLocation int            `json:"StmtLocation"`
			StmtLen      int            `json:"StmtLen"`
		}
		err := decoder.Decode(&raw)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read the tree of the statements: %w", err)
		}
		statements = append(statements, statement{
			Tree:     raw.Stmt,
			Location: raw.StmtLocation,
			Length:   raw.StmtLen,
		})
	}
	return statements, nil
}

// namedQuery is the name of a query and the place of the comment that
// names it.
type namedQuery struct {
	// Offset is the place of the comment in the file.
	Offset int
	// Name is the name of the query.
	Name string
}

// queryNames reads the names of the queries of a file.
//
// The compiler of the queries names a query in a comment that stands above
// it, and the name of a statement is the name of the comment that stands
// above it.
func queryNames(text string) []namedQuery {
	var names []namedQuery
	offset := 0
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "-- name:") {
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "-- name:"))
			name, _, _ := strings.Cut(rest, ":")
			names = append(names, namedQuery{Offset: offset, Name: strings.TrimSpace(name)})
		}
		offset += len(line) + 1
	}
	return names
}

// nameOf answers the name of the query that a statement is.
//
// The compiler counts the comments that stand above a statement as a part
// of it, and the name of the query is in the last of them: the comment
// that names the query is the one that stands closest above it.
func nameOf(names []namedQuery, location, length int) string {
	name := ""
	for _, candidate := range names {
		if candidate.Offset < location || candidate.Offset >= location+length {
			continue
		}
		name = candidate.Name
	}
	if name == "" {
		return "(unnamed)"
	}
	return name
}

// queryOf reads the query of a statement.
func queryOf(path string, names []namedQuery, statement statement, schema map[string]map[string]bool) query {
	reader := &analyser{schema: schema}
	reader.statement(statement.Tree, nil)
	return query{
		File: path,
		Name: nameOf(names, statement.Location, statement.Length),
		Uses: reader.uses,
	}
}
