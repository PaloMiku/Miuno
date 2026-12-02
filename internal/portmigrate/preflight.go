/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package portmigrate

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// seedTables are the tables the migrations of this port fill themselves.
// A database that was only migrated already holds their rows, so the check
// for an empty database has to leave them alone. The verification of the copy
// still compares their keys with the source afterwards.
//
// No table of the port is filled by a migration at the moment; the set stays
// so that a table that is filled again is named here rather than reported as
// a database that is not empty.
var seedTables = map[string]bool{}

// CheckTarget refuses a database that is not the empty, fully migrated one
// the copy is written into.
//
// The copy is an INSERT ... ON CONFLICT DO NOTHING: a database that already
// holds rows keeps them, and the verification of the copy only counted rows,
// so a copy could have answered "ok" without having written a single one.
// The two checks below close that hole before the first row is written.
func CheckTarget(ctx context.Context, conn *pgx.Conn, plan *Plan, opts Options) error {
	latest, err := latestSchemaVersion()
	if err != nil {
		return err
	}

	found, err := sqlc.New(conn).PortMigrateCatalogHasTable(ctx, sqlc.PortMigrateCatalogHasTableParams{
		SchemaName: plan.TargetSchema, TableName: "misskey_go_migrations",
	})
	if err != nil {
		return fmt.Errorf("portmigrate: look for the migrations of this instance: %w", err)
	}
	if !found {
		return fmt.Errorf("portmigrate: the database to write has no %s table: run 'miuno -migrate-only' first",
			`misskey_go_migrations`)
	}

	var applied string
	query := `SELECT COALESCE(max(version), '') FROM ` + quote(plan.TargetSchema) + `.` + quote("misskey_go_migrations")
	if err := conn.QueryRow(ctx, query).Scan(&applied); err != nil {
		return fmt.Errorf("portmigrate: read the migrations of this instance: %w", err)
	}
	if applied != latest {
		return fmt.Errorf("portmigrate: the database to write is at migration %q, this binary is at %q: run 'miuno -migrate-only' first",
			applied, latest)
	}

	if opts.ForceNonempty {
		return nil
	}

	occupied := make([]string, 0)
	for _, table := range plan.Copied() {
		if seedTables[table.Table] {
			continue
		}
		count, err := countRows(ctx, conn, plan.TargetSchema, table.Table)
		if err != nil {
			return err
		}
		if count > 0 {
			occupied = append(occupied, fmt.Sprintf("%s (%d)", table.Table, count))
		}
	}
	if len(occupied) > 0 {
		return fmt.Errorf("portmigrate: these tables are not empty: %s; the copy does not overwrite rows, so use -force-nonempty only when that is what you want",
			strings.Join(occupied, ", "))
	}
	return nil
}

// censusEnums reads the values that the enum-like columns of the source
// actually hold and names the ones the target enum cannot take.
//
// Two checks of the enums are needed. The plan compares the *definitions* of
// the two types; a fork may keep a column as varchar (so there is no enum
// definition to compare) yet hold a visibility value that the port's enum
// does not know. Only the rows can tell that, and the upstream documentation
// asks for exactly this census before a real migration (§7.7 / §7.8).
func censusEnums(ctx context.Context, source querier, plan *Plan,
	sourceColumns, targetColumns map[string][]columnInfo, targetEnums map[string][]string) ([]string, error) {
	findings := make([]string, 0)

	for _, table := range plan.Copied() {
		byName := make(map[string]columnInfo, len(sourceColumns[table.Table]))
		for _, column := range sourceColumns[table.Table] {
			byName[column.Name] = column
		}

		for _, dst := range targetColumns[table.Table] {
			if dst.Type != "USER-DEFINED" {
				continue
			}
			if _, ok := byName[dst.Name]; !ok {
				continue
			}
			known := make(map[string]bool, len(targetEnums[dst.UDT]))
			for _, label := range targetEnums[dst.UDT] {
				known[label] = true
			}
			if len(known) == 0 {
				continue
			}

			query := `SELECT DISTINCT ` + quote(dst.Name) + `::text FROM ` +
				quote(plan.SourceSchema) + `.` + quote(table.Table) +
				` WHERE ` + quote(dst.Name) + ` IS NOT NULL`
			rows, err := source.Query(ctx, query)
			if err != nil {
				return nil, fmt.Errorf("portmigrate: read the values of %s.%s: %w", table.Table, dst.Name, err)
			}
			unknown := make([]string, 0)
			for rows.Next() {
				var value string
				if err := rows.Scan(&value); err != nil {
					rows.Close()
					return nil, err
				}
				if !known[value] {
					unknown = append(unknown, value)
				}
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			rows.Close()

			if len(unknown) > 0 {
				findings = append(findings, fmt.Sprintf("%s.%s holds %q, which the enum of this instance does not know",
					table.Table, dst.Name, strings.Join(unknown, ", ")))
			}
		}
	}
	return findings, nil
}
