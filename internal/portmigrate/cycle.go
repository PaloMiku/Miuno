/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package portmigrate

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// fillDeferred writes the columns that the copy held back because they point
// at a table of their own cycle.
//
// The account of an instance points at its avatar, and the file of the avatar
// points back at the account, so whichever of the two the copy writes first
// names a row that is not there yet. The rows are written without those
// columns (`TablePlan.Deferred`), and this pass writes them once every row of
// the cycle is in — which is the only moment at which both ends exist.
//
// The pass reads the source a second time rather than holding the values of
// the first read in memory: a table of a large instance is a table of hundreds
// of thousands of rows, and the process of the copy is not the place to keep
// them.

// clearDuplicateDigests empties the digest of every drive file that holds the
// same digest as an earlier file of the same account.
//
// This instance keeps one file for one digest of one account in the index
// `drive_file_md5_user_unique`, while the forks of the upstream backend did
// not: their drive can hold the same bytes several times under one account,
// and notes point at every one of those rows. The rows are kept, because the
// notes would point at nothing otherwise, and the copies after the first lose
// the digest, because the schema has one place for it and the first file of
// the account already holds it.
func clearDuplicateDigests(ctx context.Context, source querier, target *pgx.Conn, plan *Plan) (int64, error) {
	table, ok := plan.Table("drive_file")
	if !ok || !table.Copy || len(table.Key) == 0 {
		return 0, nil
	}

	query := `SELECT id FROM (
		SELECT id, row_number() OVER (PARTITION BY "userId", md5 ORDER BY id) AS n
		FROM ` + quote(plan.SourceSchema) + `.drive_file
		WHERE md5 IS NOT NULL AND md5 <> ''
	) d WHERE n > 1`

	rows, err := source.Query(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("portmigrate: read the duplicate digests of drive_file: %w", err)
	}
	defer rows.Close()

	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return 0, fmt.Errorf("portmigrate: read a duplicate digest of drive_file: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("portmigrate: read the duplicate digests of drive_file: %w", err)
	}
	if len(ids) == 0 {
		return 0, nil
	}

	tag, err := target.Exec(ctx, `UPDATE `+quote(plan.TargetSchema)+`.drive_file
		SET md5 = '' WHERE id = ANY($1) AND md5 <> ''`, ids)
	if err != nil {
		return 0, fmt.Errorf("portmigrate: clear the duplicate digests of drive_file: %w", err)
	}
	return tag.RowsAffected(), nil
}

func fillDeferred(ctx context.Context, source querier, target *pgx.Conn, plan *Plan, opts Options) (int64, error) {
	batchSize := opts.Batch
	if batchSize <= 0 {
		batchSize = 200
	}

	total := int64(0)

	for _, table := range plan.Tables {
		if !table.Copy || len(table.Deferred) == 0 {
			continue
		}

		// The row is named by the key of its table, which is not always an
		// identifier of its own: the profile of an account is keyed by the
		// account.
		queried := make([]string, 0, len(table.Key)+len(table.Deferred))
		names := make([]string, 0, len(table.Key))
		for _, column := range table.Key {
			queried = append(queried, quote(column))
			names = append(names, quote(column)+" = $"+strconv.Itoa(len(queried)))
		}
		exprs := make(map[string]string, len(table.Columns))
		for _, column := range table.Columns {
			exprs[column.Name] = column.Expr
		}
		set := make([]string, 0, len(table.Deferred))
		for _, column := range table.Deferred {
			expr := exprs[column]
			if expr == "" {
				expr = quote(column)
			}
			queried = append(queried, expr)
			set = append(set, quote(column)+" = $"+strconv.Itoa(len(queried)))
		}

		read := `SELECT ` + strings.Join(queried, ", ") +
			` FROM ` + quote(plan.SourceSchema) + `.` + quote(table.Table)
		if len(table.Key) > 0 {
			ordinals := make([]string, len(table.Key))
			for i := range table.Key {
				ordinals[i] = strconv.Itoa(i + 1)
			}
			read += ` ORDER BY ` + strings.Join(ordinals, ", ")
		}
		if opts.Limit > 0 {
			read += fmt.Sprintf(` LIMIT %d`, opts.Limit)
		}

		rows, err := source.Query(ctx, read)
		if err != nil {
			return total, fmt.Errorf("portmigrate: read the rows of %s that point back: %w", table.Table, err)
		}

		update := `UPDATE ` + quote(plan.TargetSchema) + `.` + quote(table.Table) +
			` SET ` + strings.Join(set, ", ") + ` WHERE ` + strings.Join(names, " AND ")

		batch := make([][]any, 0, batchSize)
		flush := func() error {
			if len(batch) == 0 {
				return nil
			}
			queued := &pgx.Batch{}
			for _, args := range batch {
				queued.Queue(update, args...)
			}
			results := target.SendBatch(ctx, queued)
			affected := int64(0)
			for range batch {
				tag, err := results.Exec()
				if err != nil {
					_ = results.Close()
					return fmt.Errorf("portmigrate: write the columns of %s that point back: %w", table.Table, err)
				}
				affected += tag.RowsAffected()
			}
			if err := results.Close(); err != nil {
				return fmt.Errorf("portmigrate: write the columns of %s that point back: %w", table.Table, err)
			}
			total += affected
			batch = batch[:0]
			return nil
		}

		for rows.Next() {
			values, err := rows.Values()
			if err != nil {
				rows.Close()
				return total, fmt.Errorf("portmigrate: read a row of %s: %w", table.Table, err)
			}
			batch = append(batch, values)
			if len(batch) == batchSize {
				if err := flush(); err != nil {
					rows.Close()
					return total, err
				}
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return total, fmt.Errorf("portmigrate: read the rows of %s: %w", table.Table, err)
		}
		if err := flush(); err != nil {
			return total, err
		}
	}

	return total, nil
}
