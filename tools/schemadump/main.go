/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 *
 * Command schemadump reproduces the upstream Misskey database schema.
 *
 * It applies the upstream migrations to a PostgreSQL database with
 * tools/schema/apply-upstream.mjs and writes the resulting schema to
 * schema/schema.sql. The schema is the contract every ported endpoint works
 * against, so it is generated from upstream rather than written by hand.
 *
 * Usage:
 *   go run ./tools/schemadump \
 *     -dsn "postgres://postgres:secret@127.0.0.1:5432/misskey_go" \
 *     -migrations ../upstream/misskey/packages/backend/migration \
 *     -out schema/schema.sql
 */
package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// defaultPgBin is the installation directory of the PostgreSQL client tools.
//
// The empty string means that the tools are looked up on the PATH of the
// machine, which is where a package manager of a Linux machine puts them. The
// directory of a Windows install is still named by the flag `-pgbin`, for the
// machines that have one.
const defaultPgBin = ""

//go:embed sql/database-exists.sql
var databaseExistsSQL string

//go:embed sql/database-marker.sql
var databaseMarkerSQL string

func main() {
	dsn := flag.String("dsn", "", "connection string of the target database")
	pgBin := flag.String("pgbin", defaultPgBin, "directory holding pg_dump")
	migrations := flag.String("migrations", "../upstream/misskey/packages/backend/migration", "path to the upstream migration directory")
	out := flag.String("out", "schema/schema.sql", "path of the generated schema file")
	workDir := flag.String("workdir", "", "scratch directory (defaults to a temporary directory)")
	drop := flag.Bool("drop", false, "drop the target database before applying the migrations")
	force := flag.Bool("force", false, "drop the target database even when the tool did not make it")
	final := flag.Bool("final", false, "write the schema of the instance: the base schema with the migrations of the port applied on top of it")
	database := flag.String("database-name", "", "name of the database the tool works on, and not the name the DSN carries")
	flag.Parse()

	if *dsn == "" {
		fmt.Fprintln(os.Stderr, "schemadump: -dsn is required")
		os.Exit(2)
	}

	// The target of the connection is resolved once, and every reader of
	// the connection string gets it: the driver of the database, the
	// client of the dump, and the driver of the migrations of the
	// upstream backend. A reader that takes a default of its own is a
	// reader that may reach another server, and the tool drops the
	// database of one server and dumps the schema of another.
	//
	// The name of the database the tool works on has one source: the name
	// the operator gives, and the name of the connection string when the
	// operator gives none. The name of the operator replaces the name of
	// the connection string, so the database of an instance is never the
	// database the tool works on.
	target, err := resolveTarget(*dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "schemadump: %v\n", err)
		os.Exit(2)
	}
	if *database != "" {
		target.Database = *database
	}
	if !databaseNamePattern.MatchString(target.Database) {
		fmt.Fprintf(os.Stderr, "schemadump: the name %q of the database is not the name of a database of the tools\n", target.Database)
		os.Exit(2)
	}
	// The connection string the tool works with says the target in one
	// place, and the tool checks that it does before it touches a
	// database.
	if err := checkTarget(target); err != nil {
		fmt.Fprintf(os.Stderr, "schemadump: %v\n", err)
		os.Exit(1)
	}
	*dsn = target.dsn()

	// The name of the database is written down before anything is done to
	// it: a person who reads the log has to see which database the tool
	// touches. The name is the one the tool works on, and the check above
	// has seen that it is the one every reader of the connection string
	// reads.
	fmt.Fprintf(os.Stderr, "==> the database of this run is %s\n", target.Database)

	if *final {
		// The operator who names no path gets the schema of the instance.
		// The path of the upstream schema stays the default of the other
		// mode, and that file is the one every installation migrates from.
		if !flagPassed("out") {
			*out = finalSchema
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		if err := runFinal(ctx, target, *pgBin, *out, *drop, *force); err != nil {
			fmt.Fprintf(os.Stderr, "schemadump: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := run(target, *pgBin, *migrations, *out, *workDir, *drop, *force); err != nil {
		fmt.Fprintf(os.Stderr, "schemadump: %v\n", err)
		os.Exit(1)
	}
}

func run(target target, pgBin, migrations, out, workDir string, drop, force bool) error {
	if _, err := os.Stat(migrations); err != nil {
		return fmt.Errorf("migration directory %s is not readable: %w", migrations, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	dsn := target.dsn()
	made, err := ensureDatabase(ctx, dsn, drop, force)
	if err != nil {
		return err
	}

	// The scratch database of the tool is taken away when the run is done:
	// a machine that keeps a database of a hundred tables that only the
	// next run needs is a machine that fills up. The database that is
	// taken away is the one this run made: a database that was there
	// before may be the database of a person.
	//
	// The failure of the cleanup does not fail the run: the run has
	// written the schema, and a database that could not be taken away does
	// not make the schema wrong. The next run drops it.
	defer func() {
		if !made {
			return
		}
		if err := takeDatabaseAway(ctx, dsn); err != nil {
			fmt.Fprintf(os.Stderr, "schemadump: %v\n", err)
		}
	}()

	work, cleanup, err := prepareWorkDir(workDir)
	if err != nil {
		return err
	}
	defer cleanup()

	if err := prepareNodeModules(ctx, work); err != nil {
		return err
	}

	applier, stage, err := stageMigrations(migrations, work)
	if err != nil {
		return err
	}

	fmt.Fprintln(os.Stderr, "==> applying upstream migrations")
	if err := runNode(ctx, applier, stage, target.nodeURL()); err != nil {
		return err
	}

	fmt.Fprintln(os.Stderr, "==> dumping schema")
	schema, err := pgDump(ctx, pgBin, target)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	header := "-- SPDX-FileCopyrightText: misskey-go contributors\n" +
		"-- SPDX-License-Identifier: AGPL-3.0-only\n" +
		"--\n" +
		"-- Database schema of the upstream Misskey backend.\n" +
		"-- Generated by `go run ./tools/schemadump`; do not edit by hand.\n\n"
	if err := os.WriteFile(out, []byte(header+schema), 0o644); err != nil {
		return err
	}

	return reportWritten(out)
}

// reportWritten tells what was written and how big it is.
//
// The size is the size of the file on disk and not the size of the dump:
// the file carries a head that the dump does not, and a number that does
// not match the file is a number that makes a person doubt the file.
func reportWritten(out string) error {
	info, err := os.Stat(out)
	if err != nil {
		return fmt.Errorf("ask for the size of %s: %w", out, err)
	}
	fmt.Printf("wrote %s (%d bytes)\n", out, info.Size())
	return nil
}

// flagPassed answers whether the operator named the flag on the command
// line.
//
// The flag package visits only the flags that were given, so a flag that
// carries its default is not one that the operator asked for.
func flagPassed(name string) bool {
	passed := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == name {
			passed = true
		}
	})
	return passed
}

// ensureDatabase creates the target database when it does not exist yet, and
// answers whether it made it.
//
// The database the tool drops is the database the tool made: the shape of
// a name says nothing about who made a database, and a person may give a
// database of their own the name of a scratch database of the tools. The
// mark of the tool on the database is what tells the two apart, and
// `-force` is the way past it.
//
// The answer is what tells the caller whether the database is the tool's
// own: a database that was there before may be the database of a person,
// and the tool does not take such a database away.
func ensureDatabase(ctx context.Context, dsn string, drop, force bool) (bool, error) {
	conn, target, err := adminConn(ctx, dsn)
	if err != nil {
		return false, err
	}
	defer conn.Close(ctx)

	exists, err := databaseExists(ctx, conn, target)
	if err != nil {
		return false, err
	}

	if drop {
		if exists {
			marked, err := databaseIsMarked(ctx, conn, target)
			if err != nil {
				return false, err
			}
			if !marked && !force {
				return false, fmt.Errorf(
					"the database %q is there already and the tool did not make it; the tool drops the databases it made, and -force drops the ones it did not",
					target)
			}
		}
		if err := dropDatabase(ctx, conn, target); err != nil {
			return false, err
		}
		fmt.Fprintf(os.Stderr, "==> dropped database %s\n", target)
		exists = false
	}

	if exists {
		// The database is there and the tool did not make it, and the
		// migrations of the upstream backend would be applied to it. A
		// database of a person is not a scratch database of the tool, and
		// `-force` is the way past it.
		marked, err := databaseIsMarked(ctx, conn, target)
		if err != nil {
			return false, err
		}
		if !marked && !force {
			return false, fmt.Errorf(
				"the database %q is there already and the tool did not make it; the tool works on the databases it made, and -force says that it may work on this one as well",
				target)
		}
		return false, nil
	}

	if _, err := conn.Exec(ctx, `CREATE DATABASE "`+target+`"`); err != nil {
		return false, fmt.Errorf("create database: %w", err)
	}
	if err := markDatabase(ctx, conn, target); err != nil {
		return false, err
	}
	fmt.Fprintf(os.Stderr, "==> created database %s\n", target)
	return true, nil
}

// scratchMarker is the comment of a database that the tool made.
//
// The tool drops the databases it made and refuses to drop the ones it did
// not. The shape of the name of a database says nothing about who made it:
// `miuno_prod` and `miuno_main` are names a person gives to a database of
// their own, and the tool drops the database it is given with FORCE, which
// closes the sessions of the people who are in it.
const scratchMarker = "the scratch database of the tool schemadump of Miuno"

// markDatabase writes the mark of the tool on the database.
//
// The name of the database is a name of that shape and carries no quote, so
// it goes into the statement as it is.
func markDatabase(ctx context.Context, conn *pgx.Conn, name string) error {
	statement := `COMMENT ON DATABASE "` + name + `" IS '` + scratchMarker + `'`
	if _, err := conn.Exec(ctx, statement); err != nil {
		return fmt.Errorf("mark the database: %w", err)
	}
	return nil
}

// databaseIsMarked answers whether the database carries the mark of the tool.
func databaseIsMarked(ctx context.Context, conn *pgx.Conn, name string) (bool, error) {
	var comment *string
	err := conn.QueryRow(ctx, databaseMarkerSQL, name).Scan(&comment)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("ask for the mark of the database: %w", err)
	}
	return comment != nil && *comment == scratchMarker, nil
}

// adminConn connects to the maintenance database of the server and answers
// with the connection and with the name of the database of the DSN.
//
// The databases of the tool are made and taken away there, because the
// server does not let a connection make or drop the database it is in.
func adminConn(ctx context.Context, dsn string) (*pgx.Conn, string, error) {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, "", fmt.Errorf("parse dsn: %w", err)
	}
	target := cfg.Database
	cfg.Database = "postgres"

	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, "", fmt.Errorf("connect to postgres: %w", err)
	}
	return conn, target, nil
}

// databaseIsThere answers whether the database of the DSN is there already.
func databaseIsThere(ctx context.Context, dsn string) (bool, error) {
	conn, target, err := adminConn(ctx, dsn)
	if err != nil {
		return false, err
	}
	defer conn.Close(ctx)

	return databaseExists(ctx, conn, target)
}

// databaseExists answers whether the database is there already.
func databaseExists(ctx context.Context, conn *pgx.Conn, name string) (bool, error) {
	var exists bool
	if err := conn.QueryRow(ctx, databaseExistsSQL, name).Scan(&exists); err != nil {
		return false, fmt.Errorf("check database: %w", err)
	}
	return exists, nil
}

// dropDatabase takes the database away.
func dropDatabase(ctx context.Context, conn *pgx.Conn, name string) error {
	if _, err := conn.Exec(ctx, `DROP DATABASE IF EXISTS "`+name+`" WITH (FORCE)`); err != nil {
		return fmt.Errorf("drop database: %w", err)
	}
	return nil
}

// prepareWorkDir returns the scratch directory and its cleanup function.
func prepareWorkDir(workDir string) (string, func(), error) {
	if workDir != "" {
		if err := os.MkdirAll(workDir, 0o755); err != nil {
			return "", nil, err
		}
		return workDir, func() {}, nil
	}
	dir, err := os.MkdirTemp("", "miuno-schemadump-")
	if err != nil {
		return "", nil, err
	}
	return dir, func() { _ = os.RemoveAll(dir) }, nil
}

// stageMigrations copies the migration modules next to the node modules so
// that their imports resolve, and returns the path of the applier script and
// of the staged migration directory.
func stageMigrations(migrations, work string) (string, string, error) {
	stage := filepath.Join(work, "stage")
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return "", "", err
	}

	entries, err := os.ReadDir(migrations)
	if err != nil {
		return "", "", err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".js") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(migrations, entry.Name()))
		if err != nil {
			return "", "", err
		}
		if err := os.WriteFile(filepath.Join(stage, entry.Name()), raw, 0o644); err != nil {
			return "", "", err
		}
	}

	// The staged directory needs to be an ES module package.
	if err := os.WriteFile(filepath.Join(stage, "package.json"), []byte(`{"type":"module"}`), 0o644); err != nil {
		return "", "", err
	}

	applier, err := os.ReadFile("tools/schema/apply-upstream.mjs")
	if err != nil {
		return "", "", fmt.Errorf("read applier: %w", err)
	}
	applierPath := filepath.Join(work, "apply-upstream.mjs")
	if err := os.WriteFile(applierPath, applier, 0o644); err != nil {
		return "", "", err
	}

	return applierPath, stage, nil
}

// prepareNodeModules installs the node packages the migrations need and writes
// a stub for the native re2 package.
func prepareNodeModules(ctx context.Context, work string) error {
	modules := filepath.Join(work, "node_modules")

	if _, err := os.Stat(filepath.Join(modules, "pg")); err != nil {
		fmt.Fprintln(os.Stderr, "==> installing node modules")
		cmd := exec.CommandContext(ctx, "npm", "install", "--prefix", work, "--no-audit", "--no-fund", "--loglevel=error", "pg", "tinycolor2")
		cmd.Stdout = os.Stderr
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("npm install: %w", err)
		}
	}

	re2Dir := filepath.Join(modules, "re2")
	if err := os.MkdirAll(re2Dir, 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(re2Dir, "package.json")); err != nil {
		pkg := `{"name":"re2","version":"0.0.0-stub","type":"module","main":"index.js"}`
		if err := os.WriteFile(filepath.Join(re2Dir, "package.json"), []byte(pkg), 0o644); err != nil {
			return err
		}
	}

	stub := "// Stub of the native re2 package.\n" +
		"//\n" +
		"// The upstream migration only uses RE2 to check whether a regular\n" +
		"// expression is valid. JavaScript's RegExp accepts a superset of the\n" +
		"// RE2 syntax, which is close enough for that validation.\n" +
		"export default class RE2 extends RegExp {\n" +
		"\tconstructor(pattern, flags) {\n" +
		"\t\tsuper(pattern, flags);\n" +
		"\t}\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(re2Dir, "index.js"), []byte(stub), 0o644); err != nil {
		return err
	}

	return nil
}

// runNode applies the migrations.
//
// The driver of the migrations of the upstream backend reads a URL, and the
// URL is the one the tool built out of the target: the server, the port,
// the account and the database of it are the ones the driver of the
// database and the client of the dump read as well.
func runNode(ctx context.Context, applier, migrationDir, address string) error {
	cmd := exec.CommandContext(ctx, "node", applier, migrationDir, address)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// pgDumpBinary answers with the path of the program that dumps the schema.
//
// A directory that is named holds the program of the client tools of
// PostgreSQL, and a program of a Windows install is named `pg_dump.exe`. An
// empty directory means that the program is looked up on the PATH of the
// machine, which is where a package manager of a Linux machine puts it.
func pgDumpBinary(pgBin string) (string, error) {
	if pgBin == "" {
		path, err := exec.LookPath("pg_dump")
		if err != nil {
			return "", fmt.Errorf("pg_dump: the program is not on the PATH: %w", err)
		}
		return path, nil
	}

	name := "pg_dump"
	if _, err := os.Stat(filepath.Join(pgBin, "pg_dump.exe")); err == nil {
		name = "pg_dump.exe"
	}

	binary := filepath.Join(pgBin, name)
	if _, err := os.Stat(binary); err != nil {
		return "", fmt.Errorf("pg_dump: %s is not there: %w", binary, err)
	}
	return binary, nil
}

// pgDump writes the schema of the database to standard output.
//
// The client of the dump is told the server, the port, the account and the
// database of the target, so that it reaches the same database the tool
// worked on.
func pgDump(ctx context.Context, pgBin string, target target) (string, error) {
	binary, err := pgDumpBinary(pgBin)
	if err != nil {
		return "", err
	}

	args := []string{"--schema-only", "--no-owner", "--no-privileges"}
	args = append(args, target.dumpArgs()...)

	cmd := exec.CommandContext(ctx, binary, args...)
	if target.Password != "" {
		cmd.Env = append(os.Environ(), "PGPASSWORD="+target.Password)
	}

	out, err := cmd.Output()
	if err != nil {
		exitErr := &exec.ExitError{}
		if errors.As(err, &exitErr) {
			return "", fmt.Errorf("pg_dump: %w: %s", err, string(exitErr.Stderr))
		}
		return "", fmt.Errorf("pg_dump: %w", err)
	}
	return stripMetaCommands(string(out)), nil
}

// stripMetaCommands removes the psql meta commands that pg_dump emits.
//
// Recent PostgreSQL releases wrap the dump in `\restrict` and `\unrestrict`
// lines. They are understood by psql but are not valid SQL, so they have to
// be removed before the dump can be executed by a driver.
//
// The version of the dump is made the same as the version of every other
// dump: the number of the patch release of PostgreSQL changes the day a
// patch release comes out, and a file that carries it changes with it. The
// major version is kept, because the format of the dump does change with
// it.
func stripMetaCommands(dump string) string {
	var b strings.Builder
	for _, line := range strings.Split(dump, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "\\") {
			continue
		}
		b.WriteString(versionPattern.ReplaceAllString(line, "${1}${2}"))
		b.WriteString("\n")
	}
	return b.String()
}

// versionPattern finds the version of a dump in the lines that carry it.
//
// The lines are the ones of pg_dump that say which version of the server
// and which version of the client wrote the dump.
var versionPattern = regexp.MustCompile(`^(-- Dumped (?:from database|by pg_dump) version )([0-9]+)\..*$`)

// databaseNamePattern is the shape of the name of a database of the tools.
//
// The tool drops the database it is given with FORCE, which closes the
// sessions of the people who are in it. A name of that shape is a name the
// tool made itself, and a name that is not of that shape is refused before
// the tool touches anything.
var databaseNamePattern = regexp.MustCompile(`^miuno_[a-z_]+$`)

// checkTarget answers whether the connection string the tool works with says
// the target it resolved.
//
// The connection string is built by the tool out of the target, and the
// three readers of it read that one string. The check is the proof that
// the string says what the target says: a string that says another server
// is a server the tool drops a database on that the dump does not read.
//
// The check is the guard of every shape of a connection string that the tool
// does not know yet: the tool refuses to touch a database before it knows
// which database it is touching.
func checkTarget(target target) error {
	read, err := resolveTarget(target.dsn())
	if err != nil {
		return err
	}
	if read.Host != target.Host || read.Port != target.Port ||
		read.User != target.User || read.Database != target.Database ||
		read.Password != target.Password {
		return fmt.Errorf(
			"the connection string of the tool says the server %q, the port %q, the account %q and the database %q, and the tool works on %q, %q, %q and %q",
			read.Host, read.Port, read.User, read.Database,
			target.Host, target.Port, target.User, target.Database)
	}
	if read.Settings.Encode() != target.Settings.Encode() {
		return fmt.Errorf("the connection string of the tool does not say the settings of the connection it resolved")
	}
	return nil
}
