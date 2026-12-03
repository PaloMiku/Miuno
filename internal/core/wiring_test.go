/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package core_test

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// queriesLiteral matches the key of a struct literal that carries the queries,
// whatever the alignment gofmt gave it.
var queriesLiteral = regexp.MustCompile(`queries:\s+queries\b`)

// fieldType renders the type of a struct field.
func fieldType(fset *token.FileSet, field *ast.Field) string {
	var buf bytes.Buffer
	_ = printer.Fprint(&buf, fset, field.Type)
	return buf.String()
}

// receiverFilledQueries reports whether the body of a constructor gives the
// queries it was handed to the service it builds.
//
// Both shapes the tree uses count: the field of the literal (`queries:
// queries`) and the assignment that follows it (`s.queries = queries`).
func receiverFilledQueries(fset *token.FileSet, fn *ast.FuncDecl, constructors map[string]*ast.FuncDecl, seen map[*ast.FuncDecl]bool) bool {
	if fn.Body == nil {
		return false
	}
	if seen[fn] {
		return false
	}
	seen[fn] = true
	var buf bytes.Buffer
	_ = printer.Fprint(&buf, fset, fn.Body)
	body := buf.String()
	// The literal and the assignment are matched loosely, because gofmt aligns
	// the keys of a literal with the spaces of the widest key.
	if strings.Contains(body, "queries: queries") ||
		queriesLiteral.MatchString(body) ||
		strings.Contains(body, ".queries = queries") {
		return true
	}
	if len(constructors) == 0 {
		return false
	}

	kept := false
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		var name string
		switch callee := call.Fun.(type) {
		case *ast.Ident:
			name = callee.Name
		case *ast.SelectorExpr:
			name = callee.Sel.Name
		}
		helper := constructors[name]
		if helper == nil {
			return true
		}
		forwardsQueries := false
		for _, argument := range call.Args {
			if ident, ok := argument.(*ast.Ident); ok && ident.Name == "queries" {
				forwardsQueries = true
				break
			}
		}
		if forwardsQueries && receiverFilledQueries(fset, helper, constructors, seen) {
			kept = true
			return false
		}
		return true
	})
	return kept
}

// TestServiceConstructorsFillQueries holds every service that reads through the
// compiler of the queries to the queries it was handed.
//
// The compiler of the queries is a pointer, so a constructor that takes the
// pointer and forgets to keep it compiles, passes the tests of the domain, and
// then panics on the first request that reaches the service: the receiver of
// the generated query is nil. That happened to eight services at once when the
// queries were threaded through the domains (v0.6.10), and the gate did not
// catch it, which is why this test reads the source instead of the running
// objects.
func TestServiceConstructorsFillQueries(t *testing.T) {
	fset := token.NewFileSet()

	type service struct {
		name string
		file string
		line int
	}

	var missing []service
	scanned := 0

	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			// A file the parser cannot read is not what this test holds.
			return nil
		}

		// The constructors of the file, by the type they return.
		constructors := make(map[string]*ast.FuncDecl)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "New") {
				continue
			}
			constructors[fn.Name.Name] = fn
			constructors[strings.TrimPrefix(fn.Name.Name, "New")] = fn
		}

		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				typeSpec, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				structType, ok := typeSpec.Type.(*ast.StructType)
				if !ok || structType.Fields == nil {
					continue
				}

				holds := false
				for _, field := range structType.Fields.List {
					if len(field.Names) == 0 {
						continue
					}
					if field.Names[0].Name == "queries" && fieldType(fset, field) == "*sqlc.Queries" {
						holds = true
					}
				}
				if !holds {
					continue
				}
				scanned++

				ctor, ok := constructors[typeSpec.Name.Name]
				if !ok {
					continue
				}
				if !receiverFilledQueries(fset, ctor, constructors, make(map[*ast.FuncDecl]bool)) {
					missing = append(missing, service{
						name: typeSpec.Name.Name,
						file: path,
						line: fset.Position(ctor.Pos()).Line,
					})
				}
			}
		}

		return nil
	})
	if err != nil {
		t.Fatalf("walk the tree: %v", err)
	}

	if scanned == 0 {
		t.Fatal("no service that holds the queries was found, so the walk did not reach the source")
	}

	for _, s := range missing {
		t.Errorf("%s: the constructor at %s:%d takes the queries and never keeps them", s.name, s.file, s.line)
	}
}
