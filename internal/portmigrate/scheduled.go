/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package portmigrate

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// moveScheduledNotes writes the notes of the source that wait for a time into
// note_draft and answers with their identifiers.
//
// The historical runbook left this to the operator (§7.2 step 8): a source of
// the lineage of Firefish keeps the time in the note, while this port keeps a
// note that is not published yet as a row of note_draft. Such a note used to
// arrive already published. This pass does the part a database can do; the
// queue postScheduledNote lives in Redis and still has to be filled by the
// operator, which is why the identifiers are returned rather than hidden.
//
// The rows are not removed from note: other notes may reply to them, and a
// copy that deletes a row to which the source points is worse than one that
// names the work left to do. The plan warns about that too.
func moveScheduledNotes(ctx context.Context, source querier, target *pgx.Conn, plan *Plan, s Scheduled, batchSize int) ([]string, error) {
	has, err := hasColumn(ctx, source, plan.SourceSchema, s.Table, s.Column)
	if err != nil || !has {
		return nil, err
	}

	from, err := tableColumns(ctx, source, plan.SourceSchema, s.Table)
	if err != nil {
		return nil, err
	}
	to, err := tableColumns(ctx, target, plan.TargetSchema, "note_draft")
	if err != nil {
		return nil, err
	}

	byName := make(map[string]columnInfo, len(from))
	for _, column := range from {
		byName[column.Name] = column
	}

	names := make([]string, 0, len(to))
	types := make([]string, 0, len(to))
	present := make(map[string]bool, len(to))
	for _, column := range to {
		if column.Generated {
			continue
		}
		if _, ok := byName[column.Name]; !ok {
			continue
		}
		names = append(names, column.Name)
		types = append(types, column.Type)
		present[column.Name] = true
	}

	// These two have no counterpart in the note of the source. One of them
	// is NOT NULL without a default, so an INSERT that names only the
	// intersection would refuse every row.
	extraNames := make([]string, 0, 2)
	extraValues := make([]any, 0, 2)
	if !present["pollMultiple"] {
		extraNames = append(extraNames, "pollMultiple")
		extraValues = append(extraValues, false)
	}
	if !present["isActuallyScheduled"] {
		extraNames = append(extraNames, "isActuallyScheduled")
		extraValues = append(extraValues, true)
	}

	columns := make([]string, 0, len(names)+len(extraNames))
	for _, name := range names {
		columns = append(columns, quote(name))
	}
	for _, name := range extraNames {
		columns = append(columns, quote(name))
	}

	read := `SELECT ` + joinQuoted(names) + ` FROM ` + quote(plan.SourceSchema) + `.` + quote(s.Table) +
		` WHERE ` + quote(s.Column) + ` > now()`
	insert := `INSERT INTO ` + quote(plan.TargetSchema) + `.note_draft (` +
		joinStrings(columns) + `) VALUES (` + placeholders(len(columns)) + `) ON CONFLICT (id) DO NOTHING`

	idAt := -1
	for i, name := range names {
		if name == "id" {
			idAt = i
			break
		}
	}

	rows, err := source.Query(ctx, read)
	if err != nil {
		return nil, fmt.Errorf("portmigrate: read the notes that wait for a time: %w", err)
	}
	defer rows.Close()

	if batchSize <= 0 {
		batchSize = 200
	}

	type draft struct {
		id   string
		args []any
	}

	ids := make([]string, 0, batchSize)
	batch := make([]draft, 0, batchSize)
	var firstErr error

	flush := func() {
		if len(batch) == 0 {
			return
		}

		queued := &pgx.Batch{}
		for _, item := range batch {
			queued.Queue(insert, item.args...)
		}
		results := target.SendBatch(ctx, queued)
		failed := false
		for range batch {
			if _, err := results.Exec(); err != nil {
				failed = true
				break
			}
		}
		closeErr := results.Close()
		if !failed && closeErr == nil {
			for _, item := range batch {
				if item.id != "" {
					ids = append(ids, item.id)
				}
			}
			batch = batch[:0]
			return
		}

		// The batch runs in one implicit transaction, so one row that cannot
		// be written rolls back the rows before it. Each row is written on
		// its own then, and a refusal is reported after the rest of the rows
		// had their chance.
		for _, item := range batch {
			if _, err := target.Exec(ctx, insert, item.args...); err != nil {
				if firstErr == nil {
					firstErr = fmt.Errorf("portmigrate: write a draft of a note that waits: %w", err)
				}
				continue
			}
			if item.id != "" {
				ids = append(ids, item.id)
			}
		}
		batch = batch[:0]
	}

	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			flush()
			if firstErr != nil {
				return ids, firstErr
			}
			return ids, err
		}
		args := append(normalise(values, types), extraValues...)
		id := ""
		if idAt >= 0 && idAt < len(values) {
			if value, ok := values[idAt].(string); ok {
				id = value
			}
		}
		batch = append(batch, draft{id: id, args: args})
		if len(batch) >= batchSize {
			flush()
		}
	}
	flush()
	if err := rows.Err(); err != nil {
		return ids, err
	}
	if firstErr != nil {
		return ids, firstErr
	}
	return ids, nil
}

// tableColumns answers with the columns of one table, in their order.
func tableColumns(ctx context.Context, conn querier, schema, table string) ([]columnInfo, error) {
	all, err := readColumns(ctx, conn, schema)
	if err != nil {
		return nil, err
	}
	return all[table], nil
}

func joinQuoted(names []string) string {
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, quote(name))
	}
	return joinStrings(parts)
}

func joinStrings(parts []string) string {
	out := ""
	for i, part := range parts {
		if i > 0 {
			out += ", "
		}
		out += part
	}
	return out
}
