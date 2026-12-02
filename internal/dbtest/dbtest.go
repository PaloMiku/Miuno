//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package dbtest provides the PostgreSQL that the integration tests use.
//
// The tests that need a database carry the build tag `dbtest` and are not
// part of `go test ./...`, because a machine that holds no database still
// builds and tests the tree. They are run with
//
//	go test -tags dbtest ./...
//
// and the environment has to name a server. The workflow of the repository
// carries a PostgreSQL for them, and a person runs them against one of their
// own:
//
//	MIUNO_TEST_DATABASE=postgres://postgres:password@127.0.0.1:5432/postgres
//
// The URL is the one of a server rather than of a database: every test binary
// creates a database of its own on it, applies the migrations of the port, and
// takes the database away when the binary ends. A binary holds one database,
// and the tests of it take turns: `Pool` empties every table before it answers,
// so a test starts from the schema and from nothing else.
//
// A test binary of a package that has no `TestMain` cannot be given the
// database, so such a package writes one:
//
//	func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }
package dbtest

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db"
)

// EnvURL is the name of the variable that holds the URL of the server.
//
// It is the URL of a server and not of a database: the databases of the tests
// are created by the tests, and they are named after the moment and the process
// that created them.
const EnvURL = "MIUNO_TEST_DATABASE"

// namePrefix is the beginning of the name of every database of a test.
//
// The name carries the moment of the creation, so that a run that was killed
// before it could take its database away leaves one that the next run knows to
// be old.
const namePrefix = "miuno_test_"

// testMaxConns is the size of the pool of a test binary.
//
// It is small on purpose, and the number is not a guess at what a test needs:
// a test opens a pool to read a table, and the handful of statements it sends
// at once is far below this. What the number protects is the server.
//
// A pool that is given no size takes the size of the instance, eight
// connections for every processor of the machine (`internal/db`,
// `connsPerProcs`). On a machine of twelve processors that is ninety six
// connections for one binary, and `go test` runs the binaries of several
// packages at once: two packages that reach the database at the same moment
// ask for more connections than PostgreSQL allows by default, and the run
// fails with `SQLSTATE 53300` against a test that has nothing wrong with it.
//
// The failure is worth this comment because it is a failure of the harness
// rather than of the code under test, so it reads as a broken test and sends
// the reader to the wrong file.
const testMaxConns = 4

// stale is the age at which the database of a test that is gone is taken away.
const stale = time.Hour

// migrationsTable is the table of the bookkeeping of the migrations.
//
// The migrations table survives the emptying of the other tables, because a
// migration that is applied again is not what a test wants either.
const migrationsTable = "misskey_go_migrations"

var (
	once sync.Once

	// pool is the pool of the database of the binary, and nil when the
	// environment named no server.
	pool *db.Pool

	// server is the URL of the server.
	server string

	// database is the name of the database of the binary.
	database string

	// tables is the list of the tables of the schema.
	tables []string

	// setupErr is the failure of the creation of the database.
	setupErr error
)

// Main runs the tests of a package against a database of their own.
//
// A package that has a `TestMain` of its own calls this one, and a package that
// has none needs no database and does not call it.
func Main(m *testing.M) int {
	if os.Getenv(EnvURL) == "" {
		// The tests that need a database skip themselves, and the ones
		// that need none run as they always do.
		return m.Run()
	}

	open()

	code := m.Run()

	closeDatabase(server, database)
	return code
}

// Pool returns the pool of the database of the test.
//
// Every table of the schema is empty when the pool is handed out, so that a
// test reads what it wrote and nothing else. The pool is the one of the binary
// and it is closed by `Main`.
func Pool(t testing.TB) *db.Pool {
	t.Helper()

	if os.Getenv(EnvURL) == "" {
		t.Skip(EnvURL + " is not set, skipping the tests that need a database")
	}

	open()
	if setupErr != nil {
		t.Fatalf("the database of the tests: %v", setupErr)
	}

	empty(t)
	return pool
}

// URL returns the URL of the database of the test.
//
// A test that starts a process points it at this URL, so that the process and
// the test write to the same database.
func URL(t testing.TB) string {
	t.Helper()

	if os.Getenv(EnvURL) == "" {
		t.Skip(EnvURL + " is not set, skipping the tests that need a database")
	}

	open()
	if setupErr != nil {
		t.Fatalf("the database of the tests: %v", setupErr)
	}
	url, err := databaseURL(server, database)
	if err != nil {
		t.Fatalf("%s is not a URL: %v", EnvURL, err)
	}
	return url
}

// open creates the database of the binary the first time it is asked for one.
func open() {
	once.Do(func() {
		configured := os.Getenv(EnvURL)
		if configured == "" {
			setupErr = fmt.Errorf("%s is not set", EnvURL)
			return
		}

		server = withoutTLS(configured)
		database = namePrefix + strconv.FormatInt(time.Now().Unix(), 10) + "_" +
			strconv.Itoa(os.Getpid())

		setupErr = createDatabase(server, database)
	})
}

// withoutTLS returns the URL of the server with the TLS of it turned off.
//
// The instance reads the database with `sslmode=disable` (see
// `config.PostgresDSN`), because the database of an instance and the instance
// itself live in the same network of the operator. The tests read the
// database the same way, so a URL that names no TLS works for them as it
// does for the instance: without it, the client of the tests asks the server
// for a TLS connection that the server of the tests refuses.
//
// A URL that names a TLS of its own keeps it: the operator who wants the
// tests to speak TLS to a server that speaks it says so in the URL.
func withoutTLS(server string) string {
	parsed, err := url.Parse(server)
	if err != nil {
		return server
	}
	query := parsed.Query()
	if query.Get("sslmode") == "" {
		query.Set("sslmode", "disable")
		parsed.RawQuery = query.Encode()
	}
	return parsed.String()
}

// createDatabase creates a database and applies the migrations to it.
func createDatabase(server, name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	admin, err := pgx.Connect(ctx, server)
	if err != nil {
		return fmt.Errorf("connect to the server: %w", err)
	}
	defer admin.Close(context.WithoutCancel(ctx))

	dropStaleDatabases(ctx, admin)

	if _, err := admin.Exec(ctx, `CREATE DATABASE `+quote(name)); err != nil {
		return fmt.Errorf("create the database %s: %w", name, err)
	}

	target, err := databaseURL(server, name)
	if err != nil {
		return err
	}

	pool, err := db.Connect(ctx, db.Options{DSN: target, MaxConns: testMaxConns})
	if err != nil {
		return fmt.Errorf("connect to the database %s: %w", name, err)
	}

	if err := db.NewMigrator(pool).Up(ctx); err != nil {
		pool.Close()
		return fmt.Errorf("migrate the database %s: %w", name, err)
	}

	if err := readTables(ctx, pool); err != nil {
		pool.Close()
		return err
	}

	pool.Close()
	return nil
}

// dropStaleDatabases takes away the databases of the tests that were killed.
//
// Only the databases whose name carries the prefix of the tests are touched,
// and only the ones that are older than an hour, so that a run that started
// before this one is left alone.
func dropStaleDatabases(ctx context.Context, conn *pgx.Conn) {
	rows, err := conn.Query(ctx,
		`SELECT datname FROM pg_database WHERE datname LIKE $1`, namePrefix+"%")
	if err != nil {
		return
	}

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return
		}
		names = append(names, name)
	}
	rows.Close()

	for _, name := range names {
		stamp, ok := momentOf(name)
		if !ok || time.Since(stamp) < stale {
			continue
		}
		conn.Exec(ctx, `DROP DATABASE IF EXISTS `+quote(name))
	}
}

// momentOf returns the moment that the name of a database of a test carries.
func momentOf(name string) (time.Time, bool) {
	rest := strings.TrimPrefix(name, namePrefix)
	stamp, _, ok := strings.Cut(rest, "_")
	if !ok {
		return time.Time{}, false
	}
	seconds, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(seconds, 0), true
}

// closeDatabase takes the database of the binary away.
func closeDatabase(server, name string) {
	if name == "" {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, server)
	if err != nil {
		return
	}
	defer conn.Close(context.WithoutCancel(ctx))

	conn.Exec(ctx, `DROP DATABASE IF EXISTS `+quote(name)+` WITH (FORCE)`)
}

// readTables reads the list of the tables of the schema.
func readTables(ctx context.Context, pool *db.Pool) error {
	rows, err := pool.Query(ctx, `
		SELECT tablename FROM pg_tables
		WHERE schemaname = 'public' AND tablename <> $1`, migrationsTable)
	if err != nil {
		return fmt.Errorf("read the tables of the schema: %w", err)
	}
	defer rows.Close()

	tables = tables[:0]
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return fmt.Errorf("read a table of the schema: %w", err)
		}
		tables = append(tables, quote(name))
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read the tables of the schema: %w", err)
	}
	if len(tables) == 0 {
		return fmt.Errorf("the schema holds no table")
	}
	return nil
}

// openPool returns the pool of the database of the binary, and it connects to
// it the first time it is asked.
func openPool() error {
	if pool != nil {
		return nil
	}

	url, err := databaseURL(server, database)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	created, err := db.Connect(ctx, db.Options{DSN: url, MaxConns: testMaxConns})
	if err != nil {
		return fmt.Errorf("connect to the database %s: %w", database, err)
	}
	pool = created
	return nil
}

// empty takes every row of every table away.
//
// `TRUNCATE` with the cascade empties the tables that refer to the ones named,
// and it is one statement over the whole list rather than one per table,
// because the foreign keys of the schema are dense enough that a sequence of
// single truncations would have to be ordered.
func empty(t testing.TB) {
	t.Helper()

	if err := openPool(); err != nil {
		t.Fatalf("the database of the tests: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err := pool.Exec(ctx, `TRUNCATE `+strings.Join(tables, ", ")+` CASCADE`)
	if err != nil {
		t.Fatalf("empty the database of the tests: %v", err)
	}
}

// databaseURL returns the URL of a database of the server.
func databaseURL(server, name string) (string, error) {
	parsed, err := url.Parse(server)
	if err != nil {
		return "", err
	}
	parsed.Path = "/" + name
	return parsed.String(), nil
}

// quote quotes an identifier of the database.
func quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
