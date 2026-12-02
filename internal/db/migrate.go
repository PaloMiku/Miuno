/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package db

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/migrations"
	"github.com/PaloMiku/miuno/schema"
)

// The migration assets track the migrations that were already applied.
//
// The table is always referenced with an explicit schema, because the base
// schema is a pg_dump script that resets the search path of the session.
//
// The name of the table keeps the name the port had before it was renamed to
// Miuno. Renaming the table would leave every installation that already ran
// the migrations without a record of them, and the migrator would try to apply
// the base schema of the upstream backend again, which fails, because the
// base schema creates its tables without asking whether they are there.
//
//go:embed migration_sql/create.sql
var createMigrationsSQL string

//go:embed migration_sql/applied.sql
var appliedMigrationsSQL string

//go:embed migration_sql/applied_version.sql
var appliedMigrationVersionSQL string

//go:embed migration_sql/lock.sql
var migrationLockSQL string

//go:embed migration_sql/record.sql
var recordMigrationSQL string

//go:embed migration_sql/reset.sql
var resetSearchPathSQL string

// baseSchemaVersion is the version of the upstream schema that forms the
// base of every installation.
const baseSchemaVersion = "0000_upstream_schema"

// Migrator applies the schema of the backend to a database.
//
// The base schema is the upstream Misskey schema, reproduced from the upstream
// migrations. The migrations of the migrations package are applied on top of
// it, in version order.
type Migrator struct {
	pool       *Pool
	baseSchema string
	migrations []Migration
}

// NewMigrator returns a Migrator that carries the embedded schema and
// migrations.
func NewMigrator(pool *Pool) *Migrator {
	m := &Migrator{pool: pool, baseSchema: schema.SQL}
	m.migrations = append(m.migrations, Migration{
		Version: baseSchemaVersion,
		Name:    "upstream schema",
		SQL:     schema.SQL,
	})

	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		// The migrations are embedded, so this cannot happen. Panicking
		// keeps the failure visible at start up instead of silently
		// leaving the database unmigrated.
		panic("db: read the embedded migrations: " + err.Error())
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		body, err := fs.ReadFile(migrations.FS, entry.Name())
		if err != nil {
			panic("db: read the embedded migration " + entry.Name() + ": " + err.Error())
		}
		base := strings.TrimSuffix(entry.Name(), ".sql")
		version, name, _ := strings.Cut(base, "_")
		m.migrations = append(m.migrations, Migration{
			Version: version,
			Name:    name,
			SQL:     string(body),
		})
	}

	sort.Slice(m.migrations, func(i, j int) bool {
		return m.migrations[i].Version < m.migrations[j].Version
	})

	return m
}

// Migration is one migration of the backend.
type Migration struct {
	// Version identifies the migration and orders it.
	Version string
	// Name is the human readable name of the migration.
	Name string
	// SQL is the body of the migration.
	SQL string
}

// Migrations returns the migrations the migrator will apply.
func (m *Migrator) Migrations() []Migration {
	return append([]Migration(nil), m.migrations...)
}

// Up applies every migration that has not been applied yet.
func (m *Migrator) Up(ctx context.Context) error {
	if err := m.ensureMigrationsTable(ctx); err != nil {
		return err
	}

	applied, err := m.appliedVersions(ctx)
	if err != nil {
		return err
	}

	for _, migration := range m.migrations {
		if applied[migration.Version] {
			continue
		}
		if err := m.apply(ctx, migration); err != nil {
			return err
		}
	}

	return nil
}

// ensureMigrationsTable creates the bookkeeping table.
func (m *Migrator) ensureMigrationsTable(ctx context.Context) error {
	conn, err := m.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("db: acquire a connection: %w", err)
	}
	defer conn.Release()

	err = Transaction(ctx, conn.Conn(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, migrationLockSQL); err != nil {
			return fmt.Errorf("db: lock the migrations: %w", err)
		}
		if _, err := tx.Exec(ctx, createMigrationsSQL); err != nil {
			return fmt.Errorf("db: create the migrations table: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return nil
}

// appliedVersions returns the versions that were already applied.
func (m *Migrator) appliedVersions(ctx context.Context) (map[string]bool, error) {
	rows, err := m.pool.Query(ctx, appliedMigrationsSQL)
	if err != nil {
		return nil, fmt.Errorf("db: read the applied migrations: %w", err)
	}
	defer rows.Close()

	out := map[string]bool{}
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		out[version] = true
	}
	return out, rows.Err()
}

// apply runs one migration inside a transaction.
//
// The transaction holds the advisory lock of the migrations and asks again
// whether the version is applied: another process of the instance may have
// applied it while this one read the table. The second question is what makes
// several processes safe to start at once.
//
// The base schema empties the search path of the session. The transaction
// restores it before the next migration and after the record, and the
// connection restores it once more after the transaction, whatever the
// transaction did: a rolled back transaction and a cancelled request must not
// leave a connection without a search path in the pool.
func (m *Migrator) apply(ctx context.Context, migration Migration) (err error) {
	conn, err := m.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("db: acquire a connection: %w", err)
	}
	defer conn.Release()

	defer func() {
		resetCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, resetErr := conn.Exec(resetCtx, resetSearchPathSQL); resetErr != nil {
			resetErr = fmt.Errorf("db: reset the search path after migration %s: %w", migration.Version, resetErr)
			if err == nil {
				err = resetErr
			} else {
				err = errors.Join(err, resetErr)
			}
		}
	}()

	err = Transaction(ctx, conn.Conn(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, migrationLockSQL); err != nil {
			return fmt.Errorf("db: lock the migrations: %w", err)
		}

		var applied bool
		if err := tx.QueryRow(ctx, appliedMigrationVersionSQL, migration.Version).Scan(&applied); err != nil {
			return fmt.Errorf("db: read the migration %s: %w", migration.Version, err)
		}
		if applied {
			return nil
		}

		// The connection may have been left with an unusual search path by
		// a transaction that stopped before its own reset. The migration
		// runs with the default path of the session.
		if _, err := tx.Exec(ctx, resetSearchPathSQL); err != nil {
			return fmt.Errorf("db: reset the search path before migration %s: %w", migration.Version, err)
		}
		if _, err := tx.Exec(ctx, migration.SQL); err != nil {
			return fmt.Errorf("db: apply the migration %s: %w", migration.Version, err)
		}
		if _, err := tx.Exec(ctx, recordMigrationSQL, migration.Version, migration.Name); err != nil {
			return fmt.Errorf("db: record the migration %s: %w", migration.Version, err)
		}
		if _, err := tx.Exec(ctx, resetSearchPathSQL); err != nil {
			return fmt.Errorf("db: reset the search path after migration %s: %w", migration.Version, err)
		}
		return nil
	})
	return err
}
