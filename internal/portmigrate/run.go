/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package portmigrate

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/jackc/pgx/v5"
)

// TableResult is what the copy did with one table.
type TableResult struct {
	// Table is the name of the table.
	Table string
	// Read is the number of the rows the source answered.
	Read int64
	// Copied is the number of the rows that this instance took.
	Copied int64
	// Rejected is the number of the rows that this instance refused.
	Rejected int64
	// Skipped tells why the copy left the table alone, when it did.
	Skipped string
}

// Report is what the copy did.
type Report struct {
	// Tables is what the copy did with each table, in the order it took
	// them.
	Tables []TableResult
	// Copied is the number of the rows that this instance took.
	Copied int64
	// Rejected is the number of the rows that this instance refused.
	Rejected int64
	// Reactions is the number of the notes whose reactions the copy rebuilt
	// from the rows of `note_reaction`, when the profile asked for it.
	Reactions int64
	// Pairs is the number of the notes whose cache of the pairs the copy
	// filled from the rows of `note_reaction`, when the profile asked for it.
	Pairs int64
	// Deferred is the number of the rows whose columns that point back at
	// their own table the copy filled after the rows were in.
	Deferred int64
	// Scheduled are the drafts the copy wrote out of notes that were waiting
	// for a time. Their queue entries still have to be made by the operator.
	Scheduled []string
	// ClearedDigests is the number of drive files that held the digest of an
	// earlier file of the same account and whose digest was emptied to fit
	// the unique index of this instance.
	ClearedDigests int64
}

// Reject is a row that this instance refused.
type Reject struct {
	// Table is the table of the row.
	Table string
	// Error is what the database answered.
	Error string
	// Row is the row, as the source answered it.
	Row map[string]any `json:"row"`
}

// RejectWriter writes the rows that this instance refused.
//
// A refused row does not stop the copy: an instance that is half moved is
// worse than an instance that is moved whole and holds a list of the rows
// that did not fit, which the operator reads and decides about.
type RejectWriter struct {
	out io.Writer
}

// NewRejectWriter writes the refused rows of a copy.
func NewRejectWriter(out io.Writer) *RejectWriter {
	return &RejectWriter{out: out}
}

// rejectSink is where the copy writes the rows that it refused.
//
// It is a file in a copy that the operator runs, and a buffer in a pass of a
// table that the copy may take again.
type rejectSink interface {
	Write(reject Reject) error
}

// refusal holds the rows that one pass of a table refused.
type refusal struct {
	rows []Reject
}

// Write keeps a refused row until the pass that stands.
func (r *refusal) Write(reject Reject) error {
	r.rows = append(r.rows, reject)
	return nil
}

// commit writes the refused rows of a pass that stands.
func (r *refusal) commit(out *RejectWriter) error {
	if out == nil {
		r.rows = nil
		return nil
	}
	for _, reject := range r.rows {
		if err := out.Write(reject); err != nil {
			return err
		}
	}
	r.rows = nil
	return nil
}

// Write writes one refused row as a line of JSON.
func (w *RejectWriter) Write(reject Reject) error {
	if w == nil || w.out == nil {
		return nil
	}
	line, err := json.Marshal(reject)
	if err != nil {
		return fmt.Errorf("portmigrate: write the row that was refused: %w", err)
	}
	if _, err := w.out.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("portmigrate: write the row that was refused: %w", err)
	}
	return nil
}

// Run copies the tables of the plan into this instance.
//
// The rows are written the way the plan names them, in the order that keeps a
// table after the tables it points at, and a row that this instance refuses
// is written to the rejects rather than stopping the copy.
func Run(ctx context.Context, source querier, target *pgx.Conn, plan *Plan, opts Options, rejects *RejectWriter, onTable func(TableResult)) (*Report, error) {
	batchSize := opts.Batch
	if batchSize <= 0 {
		batchSize = 200
	}

	report := &Report{Tables: make([]TableResult, 0, len(plan.Order))}
	stats := make(map[string]TableResult, len(plan.Order))
	buffers := make(map[string]*refusal)

	merge := func(result TableResult) {
		current, ok := stats[result.Table]
		if !ok {
			stats[result.Table] = result
			return
		}
		current.Read = result.Read
		current.Copied += result.Copied
		current.Rejected = result.Rejected
		stats[result.Table] = current
	}

	commitAll := func() error {
		for name, buffer := range buffers {
			if err := buffer.commit(rejects); err != nil {
				return err
			}
			delete(buffers, name)
		}
		return nil
	}

	finish := func(table string) error {
		result := stats[table]
		if buffer, ok := buffers[table]; ok {
			if err := buffer.commit(rejects); err != nil {
				return err
			}
			delete(buffers, table)
		}
		report.Tables = append(report.Tables, result)
		report.Copied += result.Copied
		report.Rejected += result.Rejected
		delete(stats, table)
		if onTable != nil {
			onTable(result)
		}
		return nil
	}

	// The tables that point at each other have no order that satisfies every
	// key, so a row of one of them may name a row that the copy has not
	// written yet. Such a table is taken again after the rest, as long as a
	// pass carries a row: the rows that arrived are not written a second time
	// (the copy is an upsert), and a pass that carries nothing means that the
	// source points at a row that it does not hold.
	pending := make([]TablePlan, 0, 4)

	take := func(table TablePlan) (TableResult, error) {
		buffer := &refusal{}
		buffers[table.Table] = buffer

		result, err := copyTable(ctx, source, target, plan, table, batchSize, opts.Limit, buffer)
		if err != nil {
			result.Rejected = 0
			return result, err
		}

		return result, nil
	}

	exhausted := func(tables []TablePlan) error {
		names := make([]string, 0, len(tables))
		for _, table := range tables {
			names = append(names, table.Table)
			if _, ok := stats[table.Table]; !ok {
				stats[table.Table] = TableResult{Table: table.Table}
			}
			if err := finish(table.Table); err != nil {
				return err
			}
		}
		return fmt.Errorf(
			"portmigrate: the tables %s point at rows that the source does not hold, and the copy cannot fill them",
			strings.Join(names, ", "))
	}

	for _, name := range plan.Order {
		table, ok := plan.Table(name)
		if !ok || !table.Copy {
			continue
		}

		result, err := take(table)
		if err != nil {
			if !table.Cycle {
				_ = commitAll()
				return report, err
			}
			if _, ok := stats[table.Table]; !ok {
				stats[table.Table] = TableResult{Table: table.Table}
			}
			pending = append(pending, table)
			continue
		}

		merge(result)
		if table.Cycle && result.Rejected > 0 {
			pending = append(pending, table)
			continue
		}
		if err := finish(table.Table); err != nil {
			return report, err
		}
	}

	for pass := 0; len(pending) > 0; pass++ {
		if pass > len(plan.Order) {
			return report, exhausted(pending)
		}

		failed := make([]TablePlan, 0, len(pending))
		carried := int64(0)
		for _, table := range pending {
			result, err := take(table)
			if err != nil {
				failed = append(failed, table)
				continue
			}
			carried += result.Copied
			merge(result)
			if result.Rejected > 0 {
				failed = append(failed, table)
				continue
			}
			if err := finish(table.Table); err != nil {
				return report, err
			}
		}

		if carried == 0 && len(failed) == len(pending) {
			return report, exhausted(failed)
		}
		pending = failed
	}

	cleared, err := clearDuplicateDigests(ctx, source, target, plan)
	if err != nil {
		return report, err
	}
	report.ClearedDigests = cleared

	// The columns that point at a table of the same cycle are written once
	// every row of the cycle is there, which is the moment both ends exist.
	filled, err := fillDeferred(ctx, source, target, plan, opts)
	if err != nil {
		return report, err
	}
	report.Deferred = filled

	// The steps that a source needs and that no table holds are taken after
	// the rows are in: a cache that is built from the rows of another table
	// cannot be built before those rows are there.
	profile, err := ValidateProfile(plan.Profile)
	if err != nil {
		return report, err
	}
	// The counts of a source of the Iceshrimp-JS lineage are its own truth,
	// so they are recomputed only when the operator asks for it.
	if profile.RebuildReactions || opts.RecomputeReactions {
		rebuilt, err := rebuildReactions(ctx, target, plan.TargetSchema, batchSize)
		if err != nil {
			return report, err
		}
		report.Reactions = rebuilt
	}
	if profile.RebuildPairCache {
		filled, err := rebuildPairCache(ctx, target, plan.TargetSchema, batchSize)
		if err != nil {
			return report, err
		}
		report.Pairs = filled
	}
	if opts.MoveScheduled && profile.Scheduled != nil {
		ids, err := moveScheduledNotes(ctx, source, target, plan, *profile.Scheduled, batchSize)
		if err != nil {
			return report, err
		}
		report.Scheduled = ids
	}

	return report, nil
}

// copyTable copies one table.
func copyTable(ctx context.Context, source querier, target *pgx.Conn, plan *Plan, table TablePlan, batchSize, limit int, rejects rejectSink) (TableResult, error) {
	result := TableResult{Table: table.Table}

	// The columns that point at a table of the same cycle are filled after
	// every row is in, because a row that needs another row of its table
	// cannot be written with it.
	held := make(map[string]bool, len(table.Deferred))
	for _, column := range table.Deferred {
		held[column] = true
	}

	names := make([]string, 0, len(table.Columns))
	exprs := make([]string, 0, len(table.Columns))
	types := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		if held[column.Name] {
			continue
		}
		names = append(names, quote(column.Name))
		exprs = append(exprs, column.Expr)
		types = append(types, column.Type)
	}

	query := `SELECT ` + strings.Join(exprs, ", ") +
		` FROM ` + quote(plan.SourceSchema) + `.` + quote(table.Table)
	if limit > 0 {
		query += fmt.Sprintf(` LIMIT %d`, limit)
	}

	rows, err := source.Query(ctx, query)
	if err != nil {
		return result, fmt.Errorf("portmigrate: read the rows of %s: %w", table.Table, err)
	}
	defer rows.Close()

	insert := `INSERT INTO ` + quote(plan.TargetSchema) + `.` + quote(table.Table) +
		` (` + strings.Join(names, ", ") + `) VALUES (` + placeholders(len(names)) + `) ON CONFLICT DO NOTHING`

	batch := make([][]any, 0, batchSize)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}

		queued := &pgx.Batch{}
		for _, args := range batch {
			queued.Queue(insert, args...)
		}

		// The batch runs in one implicit transaction, so a row that this
		// instance refuses rolls back the rows before it as well and leaves
		// the connection with the error of the first failure. The whole batch
		// is then written one row at a time, which puts every row in its own
		// transaction and keeps one refusal from stopping the copy.
		results := target.SendBatch(ctx, queued)
		affected := int64(0)
		failed := false
		for range batch {
			tag, err := results.Exec()
			if err != nil {
				failed = true
				break
			}
			affected += int64(tag.RowsAffected())
		}
		closeErr := results.Close()
		if !failed && closeErr != nil {
			failed = true
		}
		if !failed {
			result.Copied += affected
			batch = batch[:0]
			return nil
		}

		for _, args := range batch {
			tag, err := target.Exec(ctx, insert, args...)
			if err != nil {
				result.Rejected++
				if err := rejects.Write(Reject{
					Table: table.Table,
					Error: err.Error(),
					Row:   rowOf(names, args),
				}); err != nil {
					// The copy stops on the rejects: a run that cannot write
					// the rows it refused leaves the operator with a half
					// copy and no record of what did not fit.
					return err
				}
				continue
			}
			if tag.RowsAffected() > 0 {
				result.Copied++
			}
		}

		batch = batch[:0]
		return nil
	}

	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return result, fmt.Errorf("portmigrate: read a row of %s: %w", table.Table, err)
		}

		result.Read++
		batch = append(batch, normalise(values, types))

		if len(batch) == batchSize {
			if err := flush(); err != nil {
				return result, err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return result, fmt.Errorf("portmigrate: read the rows of %s: %w", table.Table, err)
	}
	if err := flush(); err != nil {
		return result, err
	}

	return result, nil
}

// placeholders names the parameters of a statement of n values.
func placeholders(n int) string {
	parts := make([]string, 0, n)
	for i := 1; i <= n; i++ {
		parts = append(parts, fmt.Sprintf("$%d", i))
	}
	return strings.Join(parts, ", ")
}

// rowOf pairs the values of a row with the names of their columns.
func rowOf(names []string, values []any) map[string]any {
	row := make(map[string]any, len(values))
	for i, value := range values {
		name := strings.Trim(names[i], `"`)
		row[name] = value
	}
	return row
}

// normalise writes the values the way the columns of this instance hold them.
//
// The driver answers with the types of the source, and the two databases do
// not always name a value the same way: a column of JSON answers with bytes,
// and a column of text answers with a word. The bytes of a column of JSON are
// the text of it, so the copy hands the database the text.
func normalise(values []any, types []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		raw, ok := value.([]byte)
		if ok && i < len(types) && isTextType(types[i]) {
			out[i] = string(raw)
			continue
		}
		out[i] = value
	}
	return out
}

// isTextType tells whether a column holds text that the driver answers with
// bytes.
func isTextType(dataType string) bool {
	switch dataType {
	case "json", "jsonb", "xml", "character varying", "character", "text", "uuid", "ARRAY":
		return true
	default:
		return false
	}
}
