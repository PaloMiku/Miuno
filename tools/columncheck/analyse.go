/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import "sort"

// statementKind is the kind of a statement of a query.
type statementKind int

const (
	// statementSelect is a statement that reads.
	statementSelect statementKind = iota
	// statementInsert is a statement that inserts.
	statementInsert
	// statementUpdate is a statement that updates.
	statementUpdate
	// statementDelete is a statement that deletes.
	statementDelete
)

// onConflictUpdate is the action of a conflict that updates the row.
//
// The action of a conflict is a number in the tree of the compiler, and
// the number of an update is this one.
const onConflictUpdate = 3

// The operators of a set operation are numbers in the tree of the compiler.
const (
	setOperationUnion     = 1
	setOperationIntersect = 2
	setOperationExcept    = 3
)

// kindOf answers the kind of a statement.
//
// A statement that inserts names the table it inserts into, a statement
// that updates and a statement that deletes name the tables they work on,
// and a statement that updates names the columns it sets.
func kindOf(tree map[string]any) statementKind {
	if relation, ok := tree["Relation"]; ok && relation != nil {
		return statementInsert
	}
	if relations, ok := tree["Relations"]; ok && relations != nil {
		if target, ok := tree["TargetList"]; ok && target != nil {
			return statementUpdate
		}
		return statementDelete
	}
	return statementSelect
}

// analyser reads the statements of the queries of the port.
//
// The analyser walks the tree of a statement and reads the columns the
// statement names. Every column is read in the scope of the statement it
// belongs to: the tables of its FROM, the table it writes, and the tables
// of the statements that stand above it.
type analyser struct {
	// schema is the schema of the instance.
	schema map[string]map[string]bool
	// uses are the columns the statement names.
	uses []columnUse
}

// columnUse is a column that a query names.
type columnUse struct {
	// Table is the name of the table in the schema. It is empty for a
	// derived table and for a column that belongs to no table.
	Table string
	// Alias is the name the table is known by in the query.
	Alias string
	// Column is the name of the column.
	Column string
	// Derived tells that the table is a subquery or a common table
	// expression: the registry says nothing about its columns.
	Derived bool
	// Verb is what the query does with the column: it reads it or it
	// writes it.
	Verb string
	// Tables are the names of the tables the query can see.
	Tables []string
	// Ambiguous tells that more than one table of the query has the
	// column.
	Ambiguous bool
	// Missing tells that the query names a table that has no such column.
	Missing bool
	// Found tells that the query names a table that has the column.
	Found bool
}

// statement reads a statement and the columns it names.
//
// The scope of a statement is the set of tables it can read from. A
// subquery opens a scope of its own above the scope of the statement that
// holds it, and a correlated subquery sees that scope as well.
//
// A statement that holds a query of its own reads that query as a
// statement of its own: the arms of a set operation and the query of an
// insert are queries with a scope of their own, and the columns they
// name belong to the tables of that scope and not to the tables of the
// statement that holds them.
func (a *analyser) statement(tree map[string]any, parent *scope) *scope {
	scope := &scope{parent: parent}
	a.commonTableExpressions(tree, scope)
	a.tables(tree, scope)
	a.written(tree, scope)
	walk := scope
	if isSetOperation(tree) {
		walk = a.setOperation(tree, scope)
	}
	a.insertSelect(tree, scope)
	a.conflict(tree, scope)
	a.expressions(tree, walk, skipped(tree))
	if !isSetOperation(tree) {
		scope.output = a.outputColumns(tree, scope)
	}
	return scope
}

// isSetOperation answers whether a statement is a set operation.
//
// A set operation is a statement with two arms: the arms are the queries
// of a UNION, of a UNION ALL, of an INTERSECT and of an EXCEPT.
func isSetOperation(tree map[string]any) bool {
	larg, ok := tree["Larg"].(map[string]any)
	return ok && larg != nil
}

// commonTableExpressions reads the common table expressions of a statement.
//
// A common table expression is a query with a name, and the name is not a
// table of the schema: the columns of the expression are the columns the
// query it holds offers.
//
// The expression is in the scope before its own query is read: an
// expression that reads itself is a recursive expression, and it has to be
// in the scope to be read.
func (a *analyser) commonTableExpressions(tree map[string]any, scope *scope) {
	with, ok := tree["WithClause"].(map[string]any)
	if !ok {
		return
	}
	for _, item := range listItems(with["Ctes"]) {
		expression, ok := item.(map[string]any)
		if !ok {
			continue
		}
		name, _ := expression["Ctename"].(string)
		query, _ := expression["Ctequery"].(map[string]any)
		if name == "" || query == nil {
			continue
		}

		cte := source{
			Alias:   name,
			Columns: a.namedColumns(expression),
			Derived: true,
		}
		scope.addExpression(cte)

		// The query of the expression sees the expressions above it.
		inner := a.statement(query, scope)
		if len(cte.Columns) == 0 {
			scope.setExpressionColumns(name, inner.output)
		}
	}
}

// namedColumns answers the columns a common table expression names itself.
//
// An expression that names its columns is a recursive expression, and the
// columns it names are the columns it has before its own query is read.
func (a *analyser) namedColumns(expression map[string]any) []string {
	if names := stringItems(expression["Aliascolnames"]); len(names) > 0 {
		return names
	}
	return stringItems(expression["Ctecolnames"])
}

// tables reads the tables a statement reads from.
//
// The tables of a statement are the tables of its FROM, the table it
// writes, and the tables of the FROM of an update and of the USING of a
// delete.
func (a *analyser) tables(tree map[string]any, scope *scope) {
	switch kindOf(tree) {
	case statementInsert:
		relation, ok := tree["Relation"].(map[string]any)
		if !ok {
			return
		}
		target := sourceOf(relation)
		scope.add(target)
	case statementUpdate, statementDelete:
		for _, item := range listItems(tree["Relations"]) {
			if relation, ok := item.(map[string]any); ok {
				scope.add(sourceOf(relation))
			}
		}
		a.fromClause(tree["FromClause"], scope)
		if kindOf(tree) == statementDelete {
			for _, item := range listItems(tree["UsingClause"]) {
				if relation, ok := item.(map[string]any); ok {
					scope.add(sourceOf(relation))
				}
			}
		}
	default:
		a.fromClause(tree["FromClause"], scope)
	}
}

// setOperation reads the arms of a set operation and answers the scope its
// own expressions are read in.
//
// UNION, UNION ALL, INTERSECT and EXCEPT take two arms, and every arm is
// a query of its own: it has a scope of its own, with its own FROM and its
// own aliases. An arm sees the expressions that are visible where the set
// operation stands and the scope of the statement that holds the set
// operation, which is how a correlated reference of an arm finds the table
// it names. An arm does not see the tables of the other arm.
//
// The ORDER BY and the LIMIT of a set operation belong to the set
// operation and not to an arm. They name the columns the set operation
// offers, and the columns it offers are the columns of its first arm, so
// the set operation gets a scope of its own that holds them and the arms
// do not see it.
func (a *analyser) setOperation(tree map[string]any, scope *scope) *scope {
	larg, ok := tree["Larg"].(map[string]any)
	if !ok || larg == nil {
		return scope
	}
	rarg, _ := tree["Rarg"].(map[string]any)

	inner := a.statement(larg, scope)
	if rarg != nil {
		a.statement(rarg, scope)
	}

	// The columns of a set operation are the columns of its first arm:
	// every arm of a set operation offers the same columns.
	scope.output = inner.output

	output := newScope(scope)
	output.add(source{
		Alias:   setOperationName(tree),
		Columns: scope.output,
		Derived: true,
	})
	return output
}

// setOperationName answers the name a set operation is known by.
//
// A set operation has no table of its own, and the name is the name of
// the operation: a finding that names the tables of a query has to name
// something a person can read.
func setOperationName(tree map[string]any) string {
	operation, _ := tree["Op"].(float64)
	switch int(operation) {
	case setOperationUnion:
		if all, _ := tree["All"].(bool); all {
			return "union_all"
		}
		return "union"
	case setOperationIntersect:
		return "intersect"
	case setOperationExcept:
		return "except"
	}
	return "set_operation"
}

// insertSelect reads the query of an insert.
//
// The query of an insert is a query of its own: it has a scope of its own,
// with its own tables. The table the insert writes is not one of them:
// PostgreSQL refuses to name it in the query of the insert, and the
// columns the query reads are the columns of the tables the query reads.
//
// The expressions of the insert are visible in the query: they are written
// above the insert, and the query of the insert is part of it.
//
// The values of an insert are not a query: they have no table to read
// from, and the parameters of a query are not columns of the schema.
func (a *analyser) insertSelect(tree map[string]any, scope *scope) {
	if kindOf(tree) != statementInsert {
		return
	}
	selection, ok := tree["SelectStmt"].(map[string]any)
	if !ok || selection == nil {
		return
	}
	if len(listItems(selection["ValuesLists"])) > 0 {
		// The values of an insert have no table to read from.
		return
	}

	inner := newDetachedScope(scope.expressions())
	a.statement(selection, inner)
}

// conflict reads the conflict clause of an insert.
//
// The conflict clause is a part of the insert of its own: the row that the
// insert would have written is the pseudo table EXCLUDED, and it is only
// there. The RETURNING clause of the insert reads the table the insert
// writes and not EXCLUDED, so the two parts of the insert do not share a
// scope: an EXCLUDED that is in the scope of the whole insert makes every
// column of the insert look ambiguous.
func (a *analyser) conflict(tree map[string]any, scope *scope) {
	if kindOf(tree) != statementInsert {
		return
	}
	conflict, ok := conflictOf(tree)
	if !ok || !updatesConflict(tree) {
		return
	}
	target := targetOf(tree)

	inner := newScope(scope)
	inner.add(source{Name: target.Name, Alias: "excluded"})
	a.expressions(conflict, inner, nil)
}

// conflictOf answers the conflict clause of an insert.
//
// An insert that has no conflict clause has no conflict.
func conflictOf(tree map[string]any) (map[string]any, bool) {
	conflict, ok := tree["OnConflictClause"].(map[string]any)
	if !ok || conflict == nil {
		return nil, false
	}
	return conflict, true
}

// updatesConflict answers whether the conflict of an insert updates the row.
//
// The action of a conflict is a number in the tree of the compiler, and
// the number of an update is this one.
func updatesConflict(tree map[string]any) bool {
	conflict, ok := conflictOf(tree)
	if !ok {
		return false
	}
	action, ok := conflict["Action"].(float64)
	return ok && int(action) == onConflictUpdate
}

// fromClause reads the tables of a FROM clause.
func (a *analyser) fromClause(node any, scope *scope) {
	for _, item := range listItems(node) {
		a.fromItem(item, scope)
	}
}

// fromItem reads one item of a FROM clause.
//
// An item of a FROM clause is a table of the schema, a query with a name,
// or a join of two of them. The condition of a join is an expression, and
// it is read with the tables of the join.
func (a *analyser) fromItem(item any, scope *scope) {
	value, ok := item.(map[string]any)
	if !ok {
		return
	}
	switch {
	case value["Relname"] != nil:
		name, _ := value["Relname"].(string)
		if value["Schemaname"] == "information_schema" {
			// PostgreSQL owns these views; their columns are outside the
			// instance's schema and its column registry.
			catalogColumns := map[string][]string{
				"tables":                  {"table_name", "table_schema", "table_type"},
				"columns":                 {"table_name", "table_schema", "column_name", "data_type", "udt_name", "character_maximum_length", "datetime_precision", "is_nullable", "column_default", "is_generated", "ordinal_position"},
				"table_constraints":       {"table_name", "table_schema", "constraint_schema", "constraint_name", "constraint_type"},
				"constraint_column_usage": {"table_name", "constraint_schema", "constraint_name"},
				"key_column_usage":        {"column_name", "constraint_schema", "constraint_name", "ordinal_position"},
			}
			if columns, ok := catalogColumns[name]; ok {
				scope.add(source{Alias: aliasOf(value), Columns: columns, Derived: true})
				return
			}
		}
		if expression, ok := scope.expression(name); ok {
			// The name of a common table expression in a FROM clause is
			// the expression itself and not a table of the schema: the
			// columns it has are the columns the expression offers.
			scope.add(source{
				Alias:   aliasOf(value),
				Columns: expression.Columns,
				Derived: true,
			})
			return
		}
		scope.add(sourceOf(value))
	case value["Subquery"] != nil:
		subquery, ok := value["Subquery"].(map[string]any)
		if !ok {
			return
		}
		inner := a.statement(subquery, scope)
		scope.add(source{
			Alias:   aliasOf(value),
			Columns: inner.output,
			Derived: true,
		})
	case value["Functions"] != nil:
		a.rangeFunction(value, scope)
	case value["Larg"] != nil:
		a.fromItem(value["Larg"], scope)
		a.fromItem(value["Rarg"], scope)
		if condition, ok := value["Quals"]; ok {
			a.expressions(condition, scope, nil)
		}
	}
}

// rangeFunction reads a function of a FROM clause that answers a set of rows.
//
// The columns of a function of the database are the columns of the
// function, and the registry of the meaning of the columns is about the
// columns of the tables of the instance: a column of a function is a
// column of a derived table, and the registry says nothing about it.
//
// The names of the columns of the functions the queries of the port use
// are known here, so that a column of a function is read as a column of
// the function and not as a column of a table of the instance.
func (a *analyser) rangeFunction(item map[string]any, scope *scope) {
	functions, ok := item["Functions"].(map[string]any)
	if !ok {
		return
	}

	columns := []string{}
	for _, entry := range listItems(functions["Items"]) {
		elements, ok := entry.([]any)
		if !ok {
			continue
		}
		for _, element := range elements {
			call, ok := element.(map[string]any)
			if !ok {
				continue
			}
			name := functionName(call)
			if name == "" {
				continue
			}
			columns = append(columns, rangeFunctionColumns[name]...)
		}
	}

	// The alias of a function may name the columns of it: the alias
	// `e(key, value)` names the column `key` and the column `value`.
	if alias, ok := item["Alias"].(map[string]any); ok {
		if names := stringItems(alias["Colnames"]); len(names) > 0 {
			columns = names
		}
	}

	scope.add(source{
		Alias:   aliasOf(item),
		Columns: columns,
		Derived: true,
	})
}

// functionName answers the name of the function of a call.
func functionName(call map[string]any) string {
	function, ok := call["Func"].(map[string]any)
	if !ok {
		return ""
	}
	name, _ := function["Name"].(string)
	return name
}

// rangeFunctionColumns holds the names of the columns of the functions of
// the database that the queries of the port use in a FROM clause.
//
// The list holds the functions the port uses and not every function of
// PostgreSQL: a function that is not in the list offers no column, and a
// query that reads a column of it is a finding that names the function.
var rangeFunctionColumns = map[string][]string{
	"jsonb_each_text": {"key", "value"},
	"json_each_text":  {"key", "value"},
	"unnest":          {"unnest"},
}

// written reads the columns a statement writes.
//
// The columns of an insert are the columns of its list, and the columns of
// an update are the columns of its set. The set of a conflict of an insert
// writes columns as well. The columns of a statement belong to the table
// the statement writes, and to no other one.
func (a *analyser) written(tree map[string]any, scope *scope) {
	target := targetOf(tree)
	if target.Name == "" {
		return
	}

	switch kindOf(tree) {
	case statementInsert:
		for _, item := range listItems(tree["Cols"]) {
			if name, ok := targetName(item); ok {
				a.write(scope, target, name)
			}
		}
		conflict, ok := conflictOf(tree)
		if !ok {
			return
		}
		if !updatesConflict(tree) {
			return
		}
		for _, item := range listItems(conflict["TargetList"]) {
			if name, ok := targetName(item); ok {
				a.write(scope, target, name)
			}
		}
	case statementUpdate:
		for _, item := range listItems(tree["TargetList"]) {
			if name, ok := targetName(item); ok {
				a.write(scope, target, name)
			}
		}
	}
}

// write records a column that a statement writes.
func (a *analyser) write(scope *scope, target source, column string) {
	a.uses = append(a.uses, columnUse{
		Table:   target.Name,
		Alias:   target.Alias,
		Column:  column,
		Derived: target.Derived,
		Verb:    "writes",
		Tables:  scope.names(),
		Found:   true,
	})
}

// expressions reads the expressions of a node and the columns they name.
//
// The walk does not go into the arguments of sqlc.arg and of sqlc.narg: the
// name of a parameter of a query is not a column of the schema, and
// sqlc.arg(rid) names the parameter with an identifier, which the tree of
// the compiler holds as a reference to a column.
func (a *analyser) expressions(node any, scope *scope, skip map[string]bool) {
	switch value := node.(type) {
	case map[string]any:
		if fields, ok := value["Fields"].(map[string]any); ok {
			a.reference(scope, columnRefOf(fields))
			return
		}
		if isArgument(value) {
			for key, child := range value {
				if key == "Args" {
					continue
				}
				a.expressions(child, scope, skip)
			}
			return
		}
		if subquery, ok := value["Subselect"].(map[string]any); ok {
			// A subquery in an expression opens a scope of its own, and it
			// sees the scope of the statement that holds it.
			if test, ok := value["Testexpr"]; ok {
				a.expressions(test, scope, skip)
			}
			a.statement(subquery, scope)
			return
		}
		for key, child := range value {
			if skip[key] {
				continue
			}
			a.expressions(child, scope, skip)
		}
	case []any:
		for _, child := range value {
			a.expressions(child, scope, skip)
		}
	}
}

// reference records the column that a reference names.
func (a *analyser) reference(scope *scope, ref columnRef) {
	if ref.Star {
		a.star(scope, ref)
		return
	}

	resolved := scope.resolve(ref.Qualifier, ref.Name, a.schema)
	switch {
	case resolved.Derived:
		// The reference names the row of a source and not a column of it:
		// the argument of to_jsonb(m) is the row of the table m stands
		// for, and the registry of the meaning of the columns says nothing
		// about a row.
		return
	case resolved.Ambiguous:
		a.uses = append(a.uses, columnUse{
			Column:    ref.Name,
			Verb:      "reads",
			Tables:    resolved.Tables,
			Ambiguous: true,
		})
	case resolved.Missing:
		a.uses = append(a.uses, columnUse{
			Table:   resolved.Source.Name,
			Alias:   resolved.Source.Alias,
			Column:  ref.Name,
			Derived: resolved.Source.Derived,
			Verb:    "reads",
			Tables:  resolved.Tables,
			Missing: true,
		})
	case resolved.Found:
		a.uses = append(a.uses, columnUse{
			Table:   resolved.Source.Name,
			Alias:   resolved.Source.Alias,
			Column:  ref.Name,
			Derived: resolved.Source.Derived,
			Verb:    "reads",
			Tables:  resolved.Tables,
			Found:   true,
		})
	default:
		a.uses = append(a.uses, columnUse{
			Column: ref.Name,
			Verb:   "reads",
			Tables: resolved.Tables,
		})
	}
}

// star records the columns that a star stands for.
//
// The star of a table is every column of the table, and the registry has to
// name every one of them.
func (a *analyser) star(scope *scope, ref columnRef) {
	if ref.Qualifier != "" {
		source, ok := scope.source(ref.Qualifier)
		if !ok {
			a.uses = append(a.uses, columnUse{
				Column: ref.Qualifier,
				Verb:   "reads",
				Tables: scope.names(),
			})
			return
		}
		a.columns(scope, source)
		return
	}

	for _, source := range scope.sources {
		a.columns(scope, source)
	}
}

// columns records every column of a table.
func (a *analyser) columns(scope *scope, source source) {
	if source.Derived {
		for _, column := range source.Columns {
			a.uses = append(a.uses, columnUse{
				Alias:   source.Alias,
				Column:  column,
				Derived: true,
				Verb:    "reads",
				Tables:  scope.names(),
				Found:   true,
			})
		}
		return
	}

	columns, ok := a.schema[source.Name]
	if !ok {
		return
	}
	names := make([]string, 0, len(columns))
	for column := range columns {
		names = append(names, column)
	}
	sort.Strings(names)
	for _, column := range names {
		a.uses = append(a.uses, columnUse{
			Table:  source.Name,
			Alias:  source.Alias,
			Column: column,
			Verb:   "reads",
			Tables: scope.names(),
			Found:  true,
		})
	}
}

// outputColumns answers the columns a query offers to the query that uses
// it.
//
// The columns of a query are the names of its target list: the name of a
// column, or the alias it is given. A star offers every column of every
// table the query reads from.
func (a *analyser) outputColumns(tree map[string]any, scope *scope) []string {
	var columns []string
	for _, item := range listItems(tree["TargetList"]) {
		target, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if name, ok := target["Name"].(string); ok && name != "" {
			columns = append(columns, name)
			continue
		}
		value, ok := target["Val"].(map[string]any)
		if !ok {
			continue
		}
		fields, ok := value["Fields"].(map[string]any)
		if !ok {
			continue
		}
		ref := columnRefOf(fields)
		if ref.Star {
			columns = append(columns, a.starColumns(scope)...)
			continue
		}
		columns = append(columns, ref.Name)
	}
	return columns
}

// starColumns answers the columns a star stands for.
func (a *analyser) starColumns(scope *scope) []string {
	var columns []string
	for _, source := range scope.sources {
		if source.Derived {
			columns = append(columns, source.Columns...)
			continue
		}
		for column := range a.schema[source.Name] {
			columns = append(columns, column)
		}
	}
	sort.Strings(columns)
	return columns
}

// sourceOf answers the table a relation of the tree names.
func sourceOf(relation map[string]any) source {
	name, _ := relation["Relname"].(string)
	return source{Name: name, Alias: aliasOf(relation)}
}

// aliasOf answers the name a relation of the tree is known by.
//
// A relation that has no alias is known by its own name.
func aliasOf(relation map[string]any) string {
	name, _ := relation["Relname"].(string)
	named, ok := relation["Alias"].(map[string]any)
	if !ok {
		return name
	}
	alias, ok := named["Aliasname"].(string)
	if !ok || alias == "" {
		return name
	}
	return alias
}

// targetOf answers the table a statement writes.
func targetOf(tree map[string]any) source {
	switch kindOf(tree) {
	case statementInsert:
		if relation, ok := tree["Relation"].(map[string]any); ok {
			return sourceOf(relation)
		}
	case statementUpdate, statementDelete:
		for _, item := range listItems(tree["Relations"]) {
			if relation, ok := item.(map[string]any); ok {
				return sourceOf(relation)
			}
		}
	}
	return source{}
}

// targetName answers the name of the column of a target of a statement.
//
// The target of an insert, of an update and of a conflict names its column
// with a field of its own, and not with a reference: the statement says
// which column it is.
func targetName(item any) (string, bool) {
	value, ok := item.(map[string]any)
	if !ok {
		return "", false
	}
	name, ok := value["Name"].(string)
	return name, ok
}

// stringItems answers the strings of a list of the tree.
func stringItems(node any) []string {
	var names []string
	for _, item := range listItems(node) {
		value, ok := item.(map[string]any)
		if !ok {
			continue
		}
		name, ok := value["Str"].(string)
		if !ok {
			continue
		}
		names = append(names, name)
	}
	return names
}

// listItems answers the items of a list of the tree.
//
// A list that is not there has no items.
func listItems(node any) []any {
	value, ok := node.(map[string]any)
	if !ok {
		return nil
	}
	items, _ := value["Items"].([]any)
	return items
}

// isArgument answers whether a node is the call of sqlc.arg or of
// sqlc.narg.
//
// The name of a parameter of a query is not a column of the schema.
//
// The call of sqlc.arg is wrapped in a node of its own in some places of
// the tree of the compiler: the wrapper holds the call, and the call holds
// the name of the parameter.
func isArgument(node map[string]any) bool {
	if call, ok := node["Arg"].(map[string]any); ok {
		return isArgument(call)
	}
	function, ok := node["Func"].(map[string]any)
	if !ok {
		return false
	}
	if schema, _ := function["Schema"].(string); schema != "sqlc" {
		return false
	}
	switch name, _ := function["Name"].(string); name {
	case "arg", "narg":
		return true
	}
	return false
}

// columnRefOf reads the column that a reference names.
//
// The parts of the name are the table and the column, and the star of a
// table is a part that carries no name. A name of one part is a column
// without a table, and a name of two parts is a column of a table.
func columnRefOf(fields map[string]any) columnRef {
	items, _ := fields["Items"].([]any)
	var names []string
	star := false
	for _, item := range items {
		part, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if name, ok := part["Str"].(string); ok {
			names = append(names, name)
			continue
		}
		star = true
	}

	ref := columnRef{Star: star}
	if star {
		// The star is the last part of the name, and the part before it
		// is the table the star belongs to.
		if len(names) > 0 {
			ref.Qualifier = names[len(names)-1]
		}
		return ref
	}

	switch len(names) {
	case 0:
	case 1:
		ref.Name = names[0]
	default:
		ref.Qualifier = names[len(names)-2]
		ref.Name = names[len(names)-1]
	}
	return ref
}

// skipped answers the keys of a statement that hold no expression.
//
// The tables of a statement are read with the scope of the statement, and
// the walk of the expressions must not read them a second time: a column
// of a subquery of a FROM belongs to the subquery and not to the
// statement.
func skipped(tree map[string]any) map[string]bool {
	skip := map[string]bool{
		"WithClause": true,
		"Relations":  true,
		"Relation":   true,
	}
	switch kindOf(tree) {
	case statementInsert:
		skip["Cols"] = true
		skip["SelectStmt"] = true
		skip["OnConflictClause"] = true
	case statementUpdate:
		skip["FromClause"] = true
	case statementDelete:
		skip["FromClause"] = true
		skip["UsingClause"] = true
	default:
		skip["FromClause"] = true
		skip["Larg"] = true
		skip["Rarg"] = true
	}
	return skip
}
