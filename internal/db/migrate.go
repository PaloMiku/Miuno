/*
 * SPDX-FileCopyrightText: Miuno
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
//go:embed migration_sql/create.sql
var createMigrationsSQL string

//go:embed migration_sql/installation.sql
var installationSQL string

//go:embed migration_sql/applied.sql
var appliedMigrationsSQL string

//go:embed migration_sql/ledger_exists.sql
var ledgerExistsSQL string

//go:embed migration_sql/applied_version.sql
var appliedMigrationVersionSQL string

//go:embed migration_sql/renumber.sql
var renumberMigrationSQL string

//go:embed migration_sql/lock.sql
var migrationLockSQL string

//go:embed migration_sql/record.sql
var recordMigrationSQL string

//go:embed migration_sql/reset.sql
var resetSearchPathSQL string

// Migrator installs the snapshot and applies subsequent releases in order.
type Migrator struct {
	pool       *Pool
	migrations []Migration
}

// NewMigrator returns a Migrator that carries the embedded migrations.
func NewMigrator(pool *Pool) *Migrator {
	m := &Migrator{pool: pool}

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

// Up installs the snapshot into an empty database and applies every migration
// that has not been applied yet.
//
// A migration is identified by its name as well as its version. Renaming or
// renumbering an applied migration is forbidden, but a local draft may be
// renumbered before it is published: the record keeps the old version and the
// name of the migration. The record is moved to the current version instead of
// running the SQL again, so a draft that grew a number does not fail at start
// up against the columns it already created.
func (m *Migrator) Up(ctx context.Context) error {
	if err := m.ensureMigrationsTable(ctx); err != nil {
		return err
	}

	applied, err := m.appliedMigrations(ctx)
	if err != nil {
		return err
	}
	if err := checkMinimumSupportedVersion(applied); err != nil {
		return err
	}

	byVersion := map[string]bool{}
	byName := map[string]string{}
	for _, record := range applied {
		byVersion[record.Version] = true
		byName[record.Name] = record.Version
	}

	for _, migration := range m.migrations {
		if byVersion[migration.Version] {
			continue
		}
		if old, ok := byName[migration.Name]; ok && old != migration.Version {
			if err := m.renumber(ctx, old, migration.Version); err != nil {
				return err
			}
			delete(byVersion, old)
			byVersion[migration.Version] = true
			continue
		}
		if err := m.apply(ctx, migration); err != nil {
			return err
		}
	}

	return nil
}

// ensureMigrationsTable creates the bookkeeping table and installs the
// snapshot into an empty database.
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
		var recorded, occupied bool
		if err := tx.QueryRow(ctx, installationSQL).Scan(&recorded, &occupied); err != nil {
			return fmt.Errorf("db: inspect installation state: %w", err)
		}
		if recorded {
			return nil
		}
		if occupied {
			return errors.New("db: non-empty database has no Miuno migration history; check the database or restore its migration records")
		}
		if _, err := tx.Exec(ctx, schema.Snapshot); err != nil {
			return fmt.Errorf("db: install schema snapshot: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return nil
}

// appliedMigration is one migration that the database recorded.
type appliedMigration struct {
	Version string
	Name    string
}

// checkMinimumSupportedVersion refuses a database that is too old for the
// migrations this build carries. Pruned migrations cannot repair such a
// database, so it has to upgrade through an earlier release first.
func checkMinimumSupportedVersion(applied []appliedMigration) error {
	floor := migrations.MinimumSupportedVersion()
	floorNumber, err := migrationVersionNumber(floor)
	if err != nil {
		return fmt.Errorf("db: invalid minimum supported migration version %q: %w", floor, err)
	}

	newest := "none"
	newestNumber := -1
	for _, record := range applied {
		n, err := migrationVersionNumber(record.Version)
		if err != nil {
			continue
		}
		if n > newestNumber {
			newestNumber = n
			newest = record.Version
		}
	}
	if newestNumber < floorNumber {
		return fmt.Errorf("db: the database migration history ends at %s, below the minimum supported version %s; upgrade with an earlier Miuno release first", newest, floor)
	}
	return nil
}

// migrationVersionNumber reads the four digit release prefix of a recorded
// migration version. The baseline record carries a hash after its prefix.
func migrationVersionNumber(version string) (int, error) {
	prefix, _, _ := strings.Cut(version, "_")
	if len(prefix) != 4 {
		return 0, fmt.Errorf("expected a four digit version prefix")
	}
	n := 0
	for _, c := range prefix {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("expected a four digit version prefix")
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}

// CheckCompatibility verifies that the database migration history can be
// upgraded by this build without changing the database. Deployment scripts use
// it before stopping the running instance, so an instance that is below the
// minimum supported version fails before any downtime.
func (m *Migrator) CheckCompatibility(ctx context.Context) error {
	var exists bool
	if err := m.pool.QueryRow(ctx, ledgerExistsSQL).Scan(&exists); err != nil {
		return fmt.Errorf("db: inspect the migration history: %w", err)
	}
	if !exists {
		return errors.New("db: the database has no migration history; initialize it or upgrade with an earlier Miuno release first")
	}
	applied, err := m.appliedMigrations(ctx)
	if err != nil {
		return err
	}
	return checkMinimumSupportedVersion(applied)
}

// appliedMigrations returns the migrations that were already applied.
func (m *Migrator) appliedMigrations(ctx context.Context) ([]appliedMigration, error) {
	rows, err := m.pool.Query(ctx, appliedMigrationsSQL)
	if err != nil {
		return nil, fmt.Errorf("db: read the applied migrations: %w", err)
	}
	defer rows.Close()

	var out []appliedMigration
	for rows.Next() {
		var record appliedMigration
		if err := rows.Scan(&record.Version, &record.Name); err != nil {
			return nil, err
		}
		out = append(out, record)
	}
	return out, rows.Err()
}

// renumber moves the record of an applied migration to a new version.
func (m *Migrator) renumber(ctx context.Context, from, to string) error {
	conn, err := m.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("db: acquire a connection: %w", err)
	}
	defer conn.Release()

	err = Transaction(ctx, conn.Conn(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, migrationLockSQL); err != nil {
			return fmt.Errorf("db: lock the migrations: %w", err)
		}
		if _, err := tx.Exec(ctx, renumberMigrationSQL, from, to); err != nil {
			return fmt.Errorf("db: renumber the migration %s to %s: %w", from, to, err)
		}
		return nil
	})
	return err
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
