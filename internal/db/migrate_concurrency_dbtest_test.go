//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package db_test

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

// TestConcurrentMigratorsApplyTheSchemaOnce runs two migrators against the
// same fresh database at the same moment.
//
// The test uses a database of its own rather than the pool of the test
// binary, because the binary's database is already migrated and the race is
// in the first application of the base schema.
func TestConcurrentMigratorsApplyTheSchemaOnce(t *testing.T) {
	configured := os.Getenv(dbtest.EnvURL)
	if configured == "" {
		t.Skip(dbtest.EnvURL + " is not set, skipping the tests that need a database")
	}

	server, name := migratorTestDatabase(t)
	adminURL := testServerURL(t, server)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("connect to the test server: %v", err)
	}
	defer admin.Close(context.WithoutCancel(ctx))

	if _, err := admin.Exec(ctx, `CREATE DATABASE `+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatalf("create the database %s: %v", name, err)
	}
	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer dropCancel()
		conn, err := pgx.Connect(dropCtx, adminURL)
		if err != nil {
			return
		}
		defer conn.Close(context.WithoutCancel(dropCtx))
		_, _ = conn.Exec(dropCtx,
			`DROP DATABASE IF EXISTS `+pgx.Identifier{name}.Sanitize()+` WITH (FORCE)`)
	})

	targetURL := testDatabaseURL(t, server, name)
	poolA, err := db.Connect(ctx, db.Options{DSN: targetURL, MaxConns: 4})
	if err != nil {
		t.Fatalf("connect the first migrator: %v", err)
	}
	t.Cleanup(poolA.Close)
	poolB, err := db.Connect(ctx, db.Options{DSN: targetURL, MaxConns: 4})
	if err != nil {
		t.Fatalf("connect the second migrator: %v", err)
	}
	t.Cleanup(poolB.Close)

	start := make(chan struct{})
	var (
		wg   sync.WaitGroup
		errs [2]error
	)
	for i, pool := range []*db.Pool{poolA, poolB} {
		wg.Add(1)
		go func(i int, pool *db.Pool) {
			defer wg.Done()
			<-start
			errs[i] = db.NewMigrator(pool).Up(ctx)
		}(i, pool)
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("migrator %d: %v", i+1, err)
		}
	}

	var applied int
	if err := poolA.QueryRow(ctx,
		`SELECT count(*) FROM public."misskey_go_migrations" WHERE version = $1`,
		"0000_upstream_schema").Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if applied != 1 {
		t.Errorf("base schema rows = %d, want 1", applied)
	}

	var schema string
	if err := poolA.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	if schema != "public" {
		t.Errorf("current_schema() = %q, want public", schema)
	}
}

// migratorTestDatabase returns the server URL and a unique database name.
//
// The name keeps the lowercase letters, digits and underscores of an
// unquoted PostgreSQL identifier, and it stays under the length limit even
// with the process id appended.
func migratorTestDatabase(t *testing.T) (string, string) {
	t.Helper()

	server := testServerURL(t, os.Getenv(dbtest.EnvURL))
	name := fmt.Sprintf("miuno_migrate_%d_%d", time.Now().UnixNano(), os.Getpid())
	return server, name
}

// testServerURL returns the URL of the server with the TLS that the test
// harness uses when the URL names none.
func testServerURL(t *testing.T, raw string) string {
	t.Helper()

	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("%s is not a URL: %v", dbtest.EnvURL, err)
	}
	query := parsed.Query()
	if query.Get("sslmode") == "" {
		query.Set("sslmode", "disable")
		parsed.RawQuery = query.Encode()
	}
	return parsed.String()
}

// testDatabaseURL returns the URL of a database on the server.
func testDatabaseURL(t *testing.T, server, name string) string {
	t.Helper()

	parsed, err := url.Parse(server)
	if err != nil {
		t.Fatal(err)
	}
	parsed.Path = "/" + url.PathEscape(name)
	return parsed.String()
}
