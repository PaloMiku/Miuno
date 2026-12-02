/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import "sort"

// scope is the set of tables a statement can read from.
//
// A statement has a scope of its own, and a subquery opens a scope above
// the scope of the statement that holds it: a column of a subquery is a
// column of the tables of the subquery, and a correlated subquery sees the
// tables of the statement that holds it as well.
type scope struct {
	// sources are the tables of the scope.
	sources []source
	// ctes are the common table expressions that are visible here.
	//
	// An expression is not a table of the scope: it is a name that the
	// FROM clauses below can use, and the columns it has are the columns
	// its own query offers. A name of an expression that no FROM clause
	// names is not a candidate for a column that carries no table, which
	// is what PostgreSQL does as well: an expression that no FROM clause
	// names is not in the query at all.
	ctes []source
	// parent is the scope of the statement that holds this one, and it is
	// nil for the outermost one.
	parent *scope
	// output are the columns the statement of the scope offers to the
	// statement that uses it: the names of its target list, or the
	// columns of the first arm of a set operation.
	output []string
}

// source is a table a scope can read from.
type source struct {
	// Name is the name of the table in the schema, and it is empty for a
	// derived table.
	Name string
	// Alias is the name the source is known by in the statement.
	Alias string
	// Columns are the columns of a derived table.
	Columns []string
	// Derived tells that the source is a subquery or a common table
	// expression: the registry says nothing about its columns.
	Derived bool
}

// newScope answers a scope of its own.
//
// The parent of the scope is the scope of the statement that holds it, and
// it is nil for the outermost one.
func newScope(parent *scope) *scope {
	return &scope{parent: parent}
}

// newDetachedScope answers a scope that holds the given expressions and
// nothing else.
//
// The scope has no parent: a query of its own inside a statement sees what
// it is given and not the tables of the statement that holds it.
func newDetachedScope(ctes []source) *scope {
	return &scope{ctes: ctes}
}

// add puts a source into the scope.
func (s *scope) add(source source) {
	s.sources = append(s.sources, source)
}

// addExpression puts a common table expression into the scope.
//
// The expression is put into the scope before its own query is read: an
// expression that reads itself is a recursive expression, and it has to be
// in the scope to be read.
func (s *scope) addExpression(cte source) {
	s.ctes = append(s.ctes, cte)
}

// setExpressionColumns puts the columns of a common table expression.
//
// The columns of an expression are the columns its own query offers, and
// the query is read after the expression is in the scope: an expression
// that names its columns keeps them, and an expression that names none
// takes the ones of its query.
func (s *scope) setExpressionColumns(name string, columns []string) {
	for i, cte := range s.ctes {
		if cte.Alias == name {
			s.ctes[i].Columns = columns
			return
		}
	}
}

// expression answers the common table expression of a name.
//
// The expressions that are visible here are the ones of this scope and the
// ones of the scopes above it, and the ones of this scope come first: an
// expression of an inner scope hides an expression of the same name of an
// outer scope.
func (s *scope) expression(name string) (source, bool) {
	for scope := s; scope != nil; scope = scope.parent {
		for _, cte := range scope.ctes {
			if cte.Alias == name {
				return cte, true
			}
		}
	}
	return source{}, false
}

// expressions answers the common table expressions that are visible here.
//
// The expressions of this scope come first, and the ones of the scopes
// above come after them, for the same reason: an expression of an inner
// scope hides an expression of the same name of an outer scope.
func (s *scope) expressions() []source {
	visible := make([]source, 0, len(s.ctes))
	visible = append(visible, s.ctes...)
	if s.parent == nil {
		return visible
	}
	return append(visible, s.parent.expressions()...)
}

// names answers the names of the tables of the scope.
//
// The names of the derived tables are in the list as well: a column that
// belongs to no table of the scope is a finding that names the tables the
// query could have meant.
func (s *scope) names() []string {
	names := make([]string, 0, len(s.sources))
	for _, source := range s.sources {
		names = append(names, source.Alias)
	}
	return names
}

// hasColumn answers whether a source has a column.
//
// The columns of a table of the schema are read from the schema, and the
// columns of a derived table are the ones the query it holds offers.
func (s source) hasColumn(column string, schema map[string]map[string]bool) bool {
	if s.Derived {
		for _, name := range s.Columns {
			if name == column {
				return true
			}
		}
		return false
	}
	columns, ok := schema[s.Name]
	if !ok {
		return false
	}
	return columns[column]
}

// source answers the source that a name stands for.
//
// A name is the name of a table of the schema, the alias of one, or the
// name of a common table expression.
func (s *scope) source(name string) (source, bool) {
	for scope := s; scope != nil; scope = scope.parent {
		for _, source := range scope.sources {
			if source.Alias == name {
				return source, true
			}
		}
	}
	return source{}, false
}

// resolution is the answer of the resolution of a column reference.
type resolution struct {
	// Source is the source the reference names.
	Source source
	// Found tells that the reference names a source that has the column.
	Found bool
	// Missing tells that the reference names a source that has no such
	// column.
	Missing bool
	// Ambiguous tells that more than one source of the scope has the
	// column.
	Ambiguous bool
	// Derived tells that the reference names the row of a source and not
	// a column of it: the registry of the meaning of the columns says
	// nothing about a row.
	Derived bool
	// Tables are the names of the sources that were looked at.
	Tables []string
}

// resolve answers the source that a reference names.
//
// A reference with a qualifier names one source of the scope, or one of the
// scopes above it. A reference without a qualifier names the column of the
// source that has it, and a reference that no source has reaches the scope
// above: that is a correlated reference.
func (s *scope) resolve(qualifier, column string, schema map[string]map[string]bool) resolution {
	for scope := s; scope != nil; scope = scope.parent {
		if qualifier != "" {
			for _, source := range scope.sources {
				if source.Alias != qualifier {
					continue
				}
				if source.hasColumn(column, schema) {
					return resolution{Source: source, Found: true, Tables: []string{source.Alias}}
				}
				return resolution{Source: source, Missing: true, Tables: []string{source.Alias}}
			}
			continue
		}

		var found []source
		for _, source := range scope.sources {
			if source.hasColumn(column, schema) {
				found = append(found, source)
			}
		}
		switch len(found) {
		case 1:
			return resolution{Source: found[0], Found: true, Tables: []string{found[0].Alias}}
		case 0:
			// A name that no source has but that a source is known by is
			// the row of that source: the argument of to_jsonb(m) is the
			// row of the table m stands for, and the columns of the row
			// are the columns of the table.
			for _, source := range scope.sources {
				if source.Alias == column {
					return resolution{Source: source, Derived: true, Tables: []string{source.Alias}}
				}
			}
			continue
		default:
			names := make([]string, 0, len(found))
			for _, source := range found {
				names = append(names, source.Alias)
			}
			sort.Strings(names)
			return resolution{Ambiguous: true, Tables: names}
		}
	}

	return resolution{Tables: s.names()}
}
