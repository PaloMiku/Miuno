/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"os"
	"regexp"
	"strconv"
	"text/template"
)

type definition struct {
	GoName  string
	Name    string
	Grouped bool
}

var chartName = regexp.MustCompile(`^[a-z_]+$`)

func definitions(source []byte) ([]definition, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "definitions.go", source, 0)
	if err != nil {
		return nil, err
	}
	var out []definition
	seen := map[string]bool{}
	for _, decl := range file.Decls {
		group, ok := decl.(*ast.GenDecl)
		if !ok || group.Tok != token.VAR {
			continue
		}
		for _, spec := range group.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Names) != 1 || len(value.Values) != 1 {
				continue
			}
			addr, ok := value.Values[0].(*ast.UnaryExpr)
			if !ok || addr.Op != token.AND {
				continue
			}
			literal, ok := addr.X.(*ast.CompositeLit)
			if !ok {
				continue
			}
			typ, ok := literal.Type.(*ast.Ident)
			if !ok || typ.Name != "Definition" {
				continue
			}
			item := definition{GoName: value.Names[0].Name}
			for _, field := range literal.Elts {
				kv, ok := field.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, ok := kv.Key.(*ast.Ident)
				if !ok {
					continue
				}
				switch key.Name {
				case "Name":
					text, ok := kv.Value.(*ast.BasicLit)
					if !ok || text.Kind != token.STRING {
						return nil, fmt.Errorf("chartqueries: %s has a nonliteral name", item.GoName)
					}
					item.Name, err = strconv.Unquote(text.Value)
					if err != nil {
						return nil, err
					}
				case "Grouped":
					value, ok := kv.Value.(*ast.Ident)
					if !ok || (value.Name != "true" && value.Name != "false") {
						return nil, fmt.Errorf("chartqueries: %s has nonliteral grouping", item.GoName)
					}
					item.Grouped = value.Name == "true"
				}
			}
			if !chartName.MatchString(item.Name) || seen[item.Name] {
				return nil, fmt.Errorf("chartqueries: invalid or duplicate name %q", item.Name)
			}
			seen[item.Name] = true
			out = append(out, item)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("chartqueries: no definitions found")
	}
	return out, nil
}

type queryVariant struct {
	definition
	Span  string
	Table string
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("chartqueries", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	check := flags.Bool("check", false, "check generated files")
	if err := flags.Parse(args); err != nil {
		return err
	}
	source, err := os.ReadFile("internal/core/chart/definitions.go")
	if err != nil {
		return err
	}
	defs, err := definitions(source)
	if err != nil {
		return err
	}
	var variants []queryVariant
	for _, def := range defs {
		variants = append(variants,
			queryVariant{definition: def, Span: "Hour", Table: "__chart__" + def.Name},
			queryVariant{definition: def, Span: "Day", Table: "__chart_day__" + def.Name})
	}
	for _, output := range []struct {
		template string
		path     string
		goFile   bool
	}{
		{"tools/chartqueries/claims.sql.tmpl", "sql/chart-claims.sql", false},
		{"tools/chartqueries/claims.go.tmpl", "internal/core/chart/claims_generated.go", true},
	} {
		text, err := os.ReadFile(output.template)
		if err != nil {
			return err
		}
		tmpl, err := template.New("queries").Option("missingkey=error").Parse(string(text))
		if err != nil {
			return err
		}
		var buffer bytes.Buffer
		if err := tmpl.Execute(&buffer, variants); err != nil {
			return err
		}
		generated := buffer.Bytes()
		if output.goFile {
			generated, err = format.Source(generated)
			if err != nil {
				return err
			}
		}
		if *check {
			existing, err := os.ReadFile(output.path)
			if err != nil {
				return err
			}
			if !bytes.Equal(existing, generated) {
				return fmt.Errorf("chartqueries: %s is stale; run make sqlc", output.path)
			}
		} else if err := os.WriteFile(output.path, generated, 0o644); err != nil {
			return err
		}
	}
	return nil
}
