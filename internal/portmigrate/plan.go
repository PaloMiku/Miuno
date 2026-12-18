/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package portmigrate

import (
	"context"
	_ "embed"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

//go:embed sql/row-estimate.sql
var rowEstimateSQL string

// Column is a column of the copy.
type Column struct {
	// Name is the name of the column in the database of this instance.
	Name string
	// Expr is what the database of the source answers for the column: the
	// name of the column of the source, or a value that the port fills in.
	Expr string
	// Type is the type of the column in the database of this instance, so
	// that a value is written the way the column holds it.
	Type string
}

// TablePlan is what the copy does with one table.
type TablePlan struct {
	// Table is the name of the table.
	Table string
	// Copy tells whether the copy takes the rows of the table.
	Copy bool
	// Reason tells why the copy leaves the table alone, when it does.
	Reason string
	// Columns are the columns that the copy writes, in the order of the
	// table of this instance.
	Columns []Column
	// SourceOnly are the columns of the source that this instance does not
	// hold. They are left behind, and the plan names them so that the
	// operator knows what the forks added.
	SourceOnly []string
	// Missing are the columns that this instance requires and the source
	// cannot fill, not even with a value the port knows.
	Missing []string
	// Incompatible are the columns that both hold under the same name but
	// whose types this instance cannot take. The plan refuses the table when
	// there are any, unless the operator allows the drift.
	Incompatible []string
	// Warnings are the differences the plan names but tolerates.
	Warnings []string
	// SourceRows is the estimate of the rows of the source.
	SourceRows int64
	// TargetRows is the count of the rows that the table holds here now.
	TargetRows int64
	// Cycle tells that the table points at itself, directly or through
	// another table, so that no order of the copy puts every table before the
	// tables it points at.
	//
	// The copy takes such a table again after the tables of the cycle, because
	// a row of it may have met a row that was not there yet: the account
	// points at its avatar, and the file of the avatar points at the account.
	Cycle bool
	// Deferred are the columns of the table that point at a table of the same
	// cycle and that may hold nothing.
	//
	// A row of two such tables cannot be written in any order — each needs the
	// other — so the copy writes the row without those columns and fills them
	// once every row of the cycle is there.
	Deferred []string
	// Key are the columns of the primary key of the table.
	//
	// The columns that are filled after the copy are filled by the key of the
	// row: `user_profile` is keyed by its account, not by an identifier of its
	// own.
	Key []string
}

// Plan is what the copy would do.
type Plan struct {
	// Profile is the program the data comes from.
	Profile string
	// SourceSchema is the schema of the source the plan reads.
	SourceSchema string
	// TargetSchema is the schema of this instance the plan writes.
	TargetSchema string
	// Tables are the plans of the tables, sorted by name.
	Tables []TablePlan
	// Order is the order the copy takes the tables in: a table comes after
	// the tables it points at.
	Order []string
	// SourceOnlyTables are the tables of the source that this instance does
	// not hold at all. They are the record of what the fork is.
	SourceOnlyTables []string
	// TargetOnlyTables are the tables of this instance that the source does
	// not hold. They stay empty, and the plan names them because a table
	// that stays empty is the one thing the operator has to know before the
	// copy: the history of a note of Misskey is one of them.
	TargetOnlyTables []string
	// Incompatible are the columns of all the tables whose types this
	// instance cannot take.
	Incompatible []string
	// EnumFindings are values the source holds in a column whose enum of
	// this instance does not know them.
	EnumFindings []string
	// Source is what the plan could learn about the program of the source.
	Source *SourceVersion
	// Warnings are the things the operator should read before the copy.
	Warnings []string
}

// Table answers with the plan of a table.
func (p *Plan) Table(name string) (TablePlan, bool) {
	for _, table := range p.Tables {
		if table.Table == name {
			return table, true
		}
	}
	return TablePlan{}, false
}

// Copied answers with the plans of the tables the copy takes.
func (p *Plan) Copied() []TablePlan {
	out := make([]TablePlan, 0, len(p.Tables))
	for _, table := range p.Tables {
		if table.Copy {
			out = append(out, table)
		}
	}
	return out
}

// Options are the decisions of the operator.
type Options struct {
	// SourceDSN is the database of the other instance. It is opened read
	// only.
	SourceDSN string
	// SourceSchema is the schema to read, `public` when it is empty.
	SourceSchema string
	// TargetSchema is the schema to write, `public` when it is empty.
	TargetSchema string
	// Profile is the name of the program the data comes from.
	Profile string
	// Tables narrows the copy to the tables it names.
	Tables []string
	// Skip adds tables that the copy leaves alone.
	Skip []string
	// Batch is the number of the rows that the copy writes in one round
	// trip. It is 200 when the operator names none.
	Batch int
	// Limit takes at most this many rows of each table. It is 0 for all of
	// them, and the flag exists for the rehearsal of a copy.
	Limit int
	// AllowTypeDrift copies a table even when a column of the source holds
	// a type this instance cannot take. The plan keeps naming the column.
	AllowTypeDrift bool
	// AllowSkippedTables lets the copy succeed when a table was left alone
	// because its required columns are missing.
	AllowSkippedTables bool
	// ForceNonempty writes into a database whose tables already hold rows.
	ForceNonempty bool
	// NoCensus skips the reading of the values that the enum-like columns
	// of the source actually hold.
	NoCensus bool
	// RecomputeReactions rebuilds the counts of the reactions from the rows
	// of note_reaction even for a source whose counts are its own truth.
	RecomputeReactions bool
	// MoveScheduled writes the notes of the source that wait for a time into
	// note_draft. The queue of the scheduled notes still has to be filled by
	// the operator: the copy names the drafts it wrote.
	MoveScheduled bool
	// DeepVerify adds the checks that read the keys and the running instance.
	DeepVerify bool
	// VerifyURL is the address of a running instance for the deep checks.
	VerifyURL string
	// AllowedPrivateNetworks are the networks the instance lets through the
	// guard of the addresses of the private networks. The deep verification
	// asks the address the operator named with them, the way the running
	// instance asks the addresses it is given.
	AllowedPrivateNetworks []string
}

// schemaOr answers with the schema the operator named, or with the default.
func schemaOr(name string) string {
	if name == "" {
		return "public"
	}
	return name
}

// quote names a column or a table the way the database reads it.
func quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// columnInfo is a column of one of the two databases.
type columnInfo struct {
	Name string
	// Type is the type of the column, with the word the database uses for
	// it: `jsonb`, `character varying`, `timestamp with time zone`.
	Type string
	// UDT is udt_name: the name of an enum type, or `_varchar` for an
	// array of varchar. Two schemas can agree on data_type and disagree here.
	UDT string
	// CharMax is the maximum length of a character column, 0 when it has
	// none. A shorter column of this instance truncates or refuses a value.
	CharMax int32
	// Precision is datetime_precision, 0 for a column that holds no time.
	Precision int32
	// Nullable tells whether the column may hold nothing.
	Nullable bool
	// HasDefault tells whether the column fills itself when the statement
	// names it not.
	HasDefault bool
	// Generated tells whether the database writes the column itself.
	Generated bool
}

// planTable is the rule of the copy of one table.
//
// It answers with the columns to write and with the columns that cannot be
// filled. A column that this instance requires, that the source does not
// hold, and that no value of the port stands for is a column that would make
// every row of the table fail, so the table is left alone rather than copied
// in part.
// isJSONType tells whether a column holds JSON. The driver decodes a value of
// one of these columns into a value of Go, and encodes a Go string as raw
// JSON, so a JSON string would lose its quotes on the way across. The copy
// reads the text of the source column instead and hands the target the JSON
// text it holds.
func isJSONType(dataType string) bool {
	return dataType == "json" || dataType == "jsonb"
}

func planTable(table string, source, target []columnInfo, synth map[string]string, compat compatOptions) TablePlan {
	plan := TablePlan{Table: table, Copy: true}

	byName := make(map[string]columnInfo, len(source))
	for _, column := range source {
		byName[column.Name] = column
	}

	for _, column := range target {
		if column.Generated {
			continue
		}

		if src, ok := byName[column.Name]; ok {
			level, why := classifyColumn(src, column, compat.SourceEnums, compat.TargetEnums)
			switch level {
			case compatFatal:
				if !compat.AllowDrift {
					plan.Incompatible = append(plan.Incompatible, column.Name+" ("+why+")")
				} else {
					plan.Warnings = append(plan.Warnings, column.Name+" ("+why+")")
				}
			case compatWarn:
				plan.Warnings = append(plan.Warnings, column.Name+" ("+why+")")
			}

			expr := quote(column.Name)
			if isJSONType(column.Type) && isJSONType(src.Type) {
				expr = "CAST(" + quote(column.Name) + " AS text)"
			}
			plan.Columns = append(plan.Columns, Column{
				Name: column.Name,
				Expr: expr,
				Type: column.Type,
			})
			continue
		}

		if expr, ok := synth[column.Name]; ok {
			plan.Columns = append(plan.Columns, Column{
				Name: column.Name,
				Expr: expr,
				Type: column.Type,
			})
			continue
		}

		if !column.Nullable && !column.HasDefault {
			plan.Missing = append(plan.Missing, column.Name)
		}
	}

	inTarget := make(map[string]bool, len(target))
	for _, column := range target {
		inTarget[column.Name] = true
	}
	for _, column := range source {
		if !inTarget[column.Name] {
			plan.SourceOnly = append(plan.SourceOnly, column.Name)
		}
	}

	switch {
	case len(plan.Missing) > 0:
		plan.Copy = false
		plan.Reason = "this instance requires the columns " + strings.Join(plan.Missing, ", ") +
			", which the source does not hold and the port cannot fill"
	case len(plan.Incompatible) > 0:
		plan.Copy = false
		plan.Reason = "these columns hold a type this instance cannot take: " +
			strings.Join(plan.Incompatible, ", ") + " (-allow-type-drift copies them anyway)"
	case len(plan.Columns) == 0:
		plan.Copy = false
		plan.Reason = "the source and this instance hold no column in common"
	}

	return plan
}

// topoOrder orders the tables so that a table comes after the tables it
// points at.
//
// The tables that take part in a cycle have no such order; they are appended
// in the order of their name, and the copy reports them, because a cycle
// means that the rows of one of the tables point at rows that are not there
// yet.
func topoOrder(tables []string, pointsAt map[string][]string) (order []string, cycles []string) {
	remaining := make(map[string]int, len(tables))
	dependents := make(map[string][]string, len(tables))

	for _, table := range tables {
		remaining[table] = 0
	}
	for table, refs := range pointsAt {
		// The keys of the map are every table of this instance, and the copy
		// takes some of them: a table that the copy leaves alone points at
		// nothing as far as the order is concerned.
		if _, ok := remaining[table]; !ok {
			continue
		}

		seen := map[string]bool{}
		for _, ref := range refs {
			if ref == table || seen[ref] {
				continue
			}
			if _, ok := remaining[ref]; !ok {
				continue
			}
			seen[ref] = true
			remaining[table]++
			dependents[ref] = append(dependents[ref], table)
		}
	}

	ready := make([]string, 0, len(tables))
	for table, count := range remaining {
		if count == 0 {
			ready = append(ready, table)
		}
	}
	sort.Strings(ready)

	for len(ready) > 0 {
		table := ready[0]
		ready = ready[1:]
		order = append(order, table)

		next := dependents[table]
		sort.Strings(next)
		for _, dependent := range next {
			remaining[dependent]--
			if remaining[dependent] == 0 {
				ready = append(ready, dependent)
				sort.Strings(ready)
			}
		}
	}

	if len(order) == len(tables) {
		return order, nil
	}

	left := make([]string, 0, len(tables)-len(order))
	for table, count := range remaining {
		if count > 0 {
			left = append(left, table)
		}
	}
	sort.Strings(left)

	return append(order, left...), left
}

// BuildPlan reads both databases and answers with the plan of the copy.
func BuildPlan(ctx context.Context, source querier, target *pgx.Conn, opts Options) (*Plan, error) {
	profile, err := ValidateProfile(opts.Profile)
	if err != nil {
		return nil, err
	}

	sourceSchema := schemaOr(opts.SourceSchema)
	targetSchema := schemaOr(opts.TargetSchema)

	sourceTables, err := readTables(ctx, source, sourceSchema)
	if err != nil {
		return nil, err
	}
	targetTables, err := readTables(ctx, target, targetSchema)
	if err != nil {
		return nil, err
	}

	sourceColumns, err := readColumns(ctx, source, sourceSchema)
	if err != nil {
		return nil, err
	}
	targetColumns, err := readColumns(ctx, target, targetSchema)
	if err != nil {
		return nil, err
	}

	sourceEnums, err := enumValues(ctx, source, sourceSchema)
	if err != nil {
		return nil, err
	}
	targetEnums, err := enumValues(ctx, target, targetSchema)
	if err != nil {
		return nil, err
	}
	compat := compatOptions{
		SourceEnums: sourceEnums,
		TargetEnums: targetEnums,
		AllowDrift:  opts.AllowTypeDrift,
	}

	plan := &Plan{
		Profile:      profile.Name,
		SourceSchema: sourceSchema,
		TargetSchema: targetSchema,
	}

	version, err := detectSource(ctx, source, sourceSchema)
	if err != nil {
		return nil, err
	}
	plan.Source = &version
	switch {
	case !version.HasMigrations:
		plan.Warnings = append(plan.Warnings,
			"the source holds no migrations table, so the plan cannot tell how far its schema drifted")
	case version.BehindUpstream:
		plan.Warnings = append(plan.Warnings, fmt.Sprintf(
			"the source stops at migration %d (%s), before the tip of the upstream chain %d: columns and tables added after that are missing here",
			version.LastTimestamp, version.LastName, upstreamTipTimestamp))
	}

	skip := make(map[string]bool, len(profile.SkipTables)+len(opts.Skip))
	for _, table := range profile.SkipTables {
		skip[table] = true
	}
	for _, table := range opts.Skip {
		skip[table] = true
	}

	wanted := make(map[string]bool, len(opts.Tables))
	for _, table := range opts.Tables {
		wanted[table] = true
		if !targetTables[table] {
			plan.Warnings = append(plan.Warnings,
				fmt.Sprintf("the table %q is not one of this instance", table))
		}
	}

	for _, table := range sortedKeys(sourceTables) {
		if wanted[table] && !targetTables[table] {
			continue
		}
		if len(wanted) > 0 && !wanted[table] {
			continue
		}
		if !targetTables[table] {
			plan.SourceOnlyTables = append(plan.SourceOnlyTables, table)
			continue
		}
		if skip[table] {
			continue
		}

		tablePlan := planTable(table, sourceColumns[table], targetColumns[table], profile.Synth[table], compat)
		plan.Tables = append(plan.Tables, tablePlan)
	}

	primary, err := readPrimaryKeys(ctx, target, targetSchema)
	if err != nil {
		return nil, err
	}
	for i := range plan.Tables {
		plan.Tables[i].Key = primary[plan.Tables[i].Table]
		plan.Incompatible = append(plan.Incompatible, plan.Tables[i].Incompatible...)
		for _, warning := range plan.Tables[i].Warnings {
			plan.Warnings = append(plan.Warnings, plan.Tables[i].Table+": "+warning)
		}
	}

	for _, table := range sortedKeys(targetTables) {
		if len(wanted) > 0 && !wanted[table] {
			continue
		}
		if sourceTables[table] || skip[table] {
			continue
		}
		plan.TargetOnlyTables = append(plan.TargetOnlyTables, table)
	}

	copied := make([]string, 0, len(plan.Tables))
	for _, table := range plan.Tables {
		if table.Copy {
			copied = append(copied, table.Table)
		}
	}

	if !opts.NoCensus {
		plan.EnumFindings, err = censusEnums(ctx, source, plan, sourceColumns, targetColumns, targetEnums)
		if err != nil {
			return nil, err
		}
		plan.Warnings = append(plan.Warnings, plan.EnumFindings...)
	}

	pointsAt, err := readForeignKeys(ctx, target, targetSchema)
	if err != nil {
		return nil, err
	}

	order, cycles := topoOrder(copied, pointsAt)
	plan.Order = order
	if len(cycles) > 0 {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf(
			"the tables %s point at each other, so no order of the copy puts every table before the tables it points at: the copy takes them in the order of their name, takes them again after the rest, and fills the columns that point back once every row is in",
			strings.Join(cycles, ", ")))

		inCycle := make(map[string]bool, len(cycles))
		for _, table := range cycles {
			inCycle[table] = true
		}
		for i := range plan.Tables {
			plan.Tables[i].Cycle = inCycle[plan.Tables[i].Table]
		}

		keys, err := readForeignKeyColumns(ctx, target, targetSchema)
		if err != nil {
			return nil, err
		}
		for i := range plan.Tables {
			table := &plan.Tables[i]
			if !table.Cycle {
				continue
			}
			nullable := map[string]bool{}
			for _, column := range targetColumns[table.Table] {
				nullable[column.Name] = column.Nullable
			}
			table.Key = primary[table.Table]
			if len(table.Key) == 0 {
				// A row that the copy cannot name cannot be filled later, so
				// the table keeps every column with its row and waits for the
				// pass that takes it again.
				table.Deferred = nil
				continue
			}
			written := map[string]bool{}
			for _, column := range table.Columns {
				written[column.Name] = true
			}
			for _, key := range keys[table.Table] {
				// Only the columns that point at the same cycle are held back,
				// and only two kinds of them: the ones that may hold nothing,
				// because a required column has to be written with its row, and
				// the ones the copy writes at all, because a column the source
				// does not hold is not a column of the source to read.
				if inCycle[key.Parent] && nullable[key.Column] && written[key.Column] {
					table.Deferred = append(table.Deferred, key.Column)
				}
			}
			sort.Strings(table.Deferred)
		}
	}

	// What the source is made of that the copy cannot do on its own is said
	// before the copy runs, not after it: the operator rehearses the copy with
	// the plan in hand.
	plan.Warnings = append(plan.Warnings, profile.Changes...)

	if profile.Scheduled != nil {
		waiting, err := countScheduled(ctx, source, sourceSchema, *profile.Scheduled)
		if err != nil {
			return nil, err
		}
		if waiting > 0 {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf(
				"%d notes of %s are not published yet (%s.%s), and this instance keeps the time of a note that waits in note_draft: they arrive published",
				waiting, profile.Name, profile.Scheduled.Table, profile.Scheduled.Column))
		}
	}

	for i := range plan.Tables {
		if !plan.Tables[i].Copy {
			continue
		}
		estimate, err := estimateRows(ctx, source, sourceSchema, plan.Tables[i].Table)
		if err != nil {
			return nil, err
		}
		plan.Tables[i].SourceRows = estimate

		count, err := countRows(ctx, target, targetSchema, plan.Tables[i].Table)
		if err != nil {
			return nil, err
		}
		plan.Tables[i].TargetRows = count
	}

	for _, table := range plan.Tables {
		if table.Copy && len(table.SourceOnly) > 0 {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf(
				"the table %q carries the columns %s, which this instance does not hold",
				table.Table, strings.Join(table.SourceOnly, ", ")))
		}
	}

	return plan, nil
}

// readTables answers with the tables of a schema.
func readTables(ctx context.Context, conn querier, schema string) (map[string]bool, error) {
	rows, err := sqlc.New(conn).PortMigrateCatalogTables(ctx, schema)
	if err != nil {
		return nil, fmt.Errorf("portmigrate: read the tables of %s: %w", schema, err)
	}
	out := map[string]bool{}
	for _, name := range rows {
		out[name] = true
	}
	return out, nil
}

// readColumns answers with the columns of every table of a schema.
func readColumns(ctx context.Context, conn querier, schema string) (map[string][]columnInfo, error) {
	rows, err := sqlc.New(conn).PortMigrateCatalogColumns(ctx, schema)
	if err != nil {
		return nil, fmt.Errorf("portmigrate: read the columns of %s: %w", schema, err)
	}
	out := map[string][]columnInfo{}
	for _, row := range rows {
		out[row.TableName] = append(out[row.TableName], columnInfo{
			Name:       row.ColumnName,
			Type:       row.DataType,
			UDT:        row.UdtName,
			CharMax:    row.CharMax,
			Precision:  row.Precision,
			Nullable:   row.IsNullable == "YES",
			HasDefault: row.HasDefault,
			Generated:  row.Generated,
		})
	}
	return out, nil
}

// readForeignKeys answers with the tables that each table points at.
func readForeignKeys(ctx context.Context, conn querier, schema string) (map[string][]string, error) {
	rows, err := sqlc.New(conn).PortMigrateCatalogForeignKeys(ctx, schema)
	if err != nil {
		return nil, fmt.Errorf("portmigrate: read the keys of %s: %w", schema, err)
	}
	out := map[string][]string{}
	for _, row := range rows {
		out[row.TableName] = append(out[row.TableName], row.ParentTable)
	}
	return out, nil
}

// foreignKey is a column that points at another table.
type foreignKey struct {
	Column string
	Parent string
}

// readForeignKeyColumns answers with the columns of every key of a schema.
//
// The answer is read by the copy of the tables that point at each other: of
// those, the columns that point back and may hold nothing are the columns the
// copy fills after the rows are in.
func readForeignKeyColumns(ctx context.Context, conn querier, schema string) (map[string][]foreignKey, error) {
	rows, err := sqlc.New(conn).PortMigrateCatalogForeignKeyColumns(ctx, schema)
	if err != nil {
		return nil, fmt.Errorf("portmigrate: read the columns of the keys of %s: %w", schema, err)
	}
	out := map[string][]foreignKey{}
	for _, row := range rows {
		out[row.TableName] = append(out[row.TableName], foreignKey{Column: row.ColumnName, Parent: row.ParentTable})
	}
	return out, nil
}

// readPrimaryKeys answers with the key of every table of a schema.
func readPrimaryKeys(ctx context.Context, conn querier, schema string) (map[string][]string, error) {
	rows, err := sqlc.New(conn).PortMigrateCatalogPrimaryKeys(ctx, schema)
	if err != nil {
		return nil, fmt.Errorf("portmigrate: read the keys of the tables of %s: %w", schema, err)
	}
	out := map[string][]string{}
	for _, row := range rows {
		out[row.TableName] = append(out[row.TableName], row.ColumnName)
	}
	return out, nil
}

// estimateRows answers with the estimate of the rows of a table.
//
// The count of a table of a million notes takes longer than the plan, so the
// plan reads the estimate that the database keeps. The verification of the
// copy counts the rows for real, because an estimate cannot tell whether the
// copy was whole.
//
// A table that the database has never counted answers a negative estimate, and
// that is not an empty table: a database that was just restored holds rows
// that nothing has analysed yet, and a plan that answered zero for it would
// tell the operator that the source is empty.
func estimateRows(ctx context.Context, conn querier, schema, table string) (int64, error) {
	var estimate int64
	err := conn.QueryRow(ctx, rowEstimateSQL, table, schema).Scan(&estimate)
	if err != nil {
		if err == pgx.ErrNoRows {
			return 0, nil
		}
		return 0, fmt.Errorf("portmigrate: estimate the rows of %s: %w", table, err)
	}
	if estimate < 0 {
		return countRows(ctx, conn, schema, table)
	}
	return estimate, nil
}

// countRows answers with the count of the rows of a table.
func countRows(ctx context.Context, conn querier, schema, table string) (int64, error) {
	var count int64
	query := `SELECT count(*) FROM ` + quote(schema) + `.` + quote(table)
	if err := conn.QueryRow(ctx, query).Scan(&count); err != nil {
		return 0, fmt.Errorf("portmigrate: count the rows of %s: %w", table, err)
	}
	return count, nil
}

// countScheduled answers with the number of the notes of the source that wait
// for the time of their publication.
//
// A source of the lineage of Firefish may hold no such column, and the answer
// is then nothing rather than an error: the plan names what it finds, and a
// column that is not there holds nothing.
func countScheduled(ctx context.Context, conn querier, schema string, scheduled Scheduled) (int64, error) {
	has, err := hasColumn(ctx, conn, schema, scheduled.Table, scheduled.Column)
	if err != nil || !has {
		return 0, err
	}

	var count int64
	query := `SELECT count(*) FROM ` + quote(schema) + `.` + quote(scheduled.Table) +
		` WHERE ` + quote(scheduled.Column) + ` > now()`
	if err := conn.QueryRow(ctx, query).Scan(&count); err != nil {
		return 0, fmt.Errorf("portmigrate: count the notes of %s that wait: %w", scheduled.Table, err)
	}
	return count, nil
}

// sortedKeys answers with the keys of a set, sorted.
func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
