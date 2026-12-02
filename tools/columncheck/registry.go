/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
)

// registryName is the name of the map that holds the registry.
//
// The registry is a map of the columns of the schema, and the map is
// written by hand, so the tool looks for it by its name.
const registryName = "Columns"

// registryEntry is one column the registry names.
type registryEntry struct {
	// Table is the table the column belongs to.
	Table string
	// Column is the name of the column.
	Column string
}

// loadRegistry reads the registry of the meaning of the columns.
//
// The registry is a Go map, and it is read as Go: the parser of the
// language finds the map literal and the keys of it. The tool does not
// import the package that holds the registry, because a tool that
// imports it would drag the driver of the database into the check of the
// registry, and the registry is a leaf of the tree.
func loadRegistry(path string) (map[string]registryEntry, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	for _, decl := range file.Decls {
		general, ok := decl.(*ast.GenDecl)
		if !ok || general.Tok != token.VAR {
			continue
		}
		for _, spec := range general.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range value.Names {
				if name.Name != registryName || i >= len(value.Values) {
					continue
				}
				literal, ok := value.Values[i].(*ast.CompositeLit)
				if !ok {
					return nil, fmt.Errorf("%s: %s is not a map of the columns", path, registryName)
				}
				return readRegistry(path, literal)
			}
		}
	}

	return nil, fmt.Errorf("%s: the registry %s is not there", path, registryName)
}

// readRegistry reads the entries of the map of the registry.
func readRegistry(path string, literal *ast.CompositeLit) (map[string]registryEntry, error) {
	registry := map[string]registryEntry{}
	for _, element := range literal.Elts {
		pair, ok := element.(*ast.KeyValueExpr)
		if !ok {
			return nil, fmt.Errorf("%s: the registry holds an entry that is not a pair", path)
		}
		key, err := stringOf(pair.Key)
		if err != nil {
			return nil, fmt.Errorf("%s: the registry holds a key that is not a string: %w", path, err)
		}
		entry, err := readRegistryEntry(path, key, pair.Value)
		if err != nil {
			return nil, err
		}
		registry[key] = entry
	}
	return registry, nil
}

// readRegistryEntry reads the table and the column of one entry.
//
// The entry names the table and the column twice: once in the key, which
// is the table and the column joined with a dot, and once in the fields of
// the entry. The fields are read, because they say which part of the key
// is the table and which part is the column. The key is the fallback, for
// an entry that carries no field.
func readRegistryEntry(path, key string, value ast.Expr) (registryEntry, error) {
	entry := registryEntry{}

	literal, ok := value.(*ast.CompositeLit)
	if !ok {
		return entry, fmt.Errorf("%s: the entry %s of the registry is not a literal", path, key)
	}

	for _, element := range literal.Elts {
		pair, ok := element.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		field, ok := pair.Key.(*ast.Ident)
		if !ok {
			continue
		}
		if field.Name != "Table" && field.Name != "Column" {
			continue
		}
		text, err := stringOf(pair.Value)
		if err != nil {
			continue
		}
		if field.Name == "Table" {
			entry.Table = text
		} else {
			entry.Column = text
		}
	}

	if entry.Table != "" && entry.Column != "" {
		return entry, nil
	}

	table, column, found := strings.Cut(key, ".")
	if !found {
		return entry, fmt.Errorf("%s: the entry %s of the registry names no column", path, key)
	}
	if entry.Table == "" {
		entry.Table = table
	}
	if entry.Column == "" {
		entry.Column = column
	}
	return entry, nil
}

// stringOf reads a string literal of Go.
func stringOf(expr ast.Expr) (string, error) {
	literal, ok := expr.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", fmt.Errorf("%s is not a string", expr)
	}
	return strconv.Unquote(literal.Value)
}
