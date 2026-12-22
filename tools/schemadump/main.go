/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 *
 * Command schemadump writes the schema made by Miuno's installation snapshot
 * and committed migrations.
 *
 * This command installs the snapshot into a scratch database, applies only
 * the migrations in this repository and writes schema/final.sql.
 *
 * Usage:
 *   go run ./tools/schemadump \
 *     -dsn "postgres://postgres:secret@127.0.0.1:5432/postgres" \
 *     -database-name miuno_schema_final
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
	snapshot := flag.Bool("snapshot", false, "write the installation snapshot instead of the schema-only dump")
	out := flag.String("out", finalSchema, "path of the generated schema file")
	drop := flag.Bool("drop", false, "drop the target database before applying the migrations")
	force := flag.Bool("force", false, "drop the target database even when the tool did not make it")
	database := flag.String("database-name", "", "name of the database the tool works on, and not the name the DSN carries")
	flag.Parse()

	if *dsn == "" {
		fmt.Fprintln(os.Stderr, "schemadump: -dsn is required")
		os.Exit(2)
	}

	// The target of the connection is resolved once, and every reader of
	// the connection string gets it: the driver of the database and the
	// client of the dump. A reader that takes a default of its own is a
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
	// The name of the database is written down before anything is done to
	// it: a person who reads the log has to see which database the tool
	// touches. The name is the one the tool works on, and the check above
	// has seen that it is the one every reader of the connection string
	// reads.
	fmt.Fprintf(os.Stderr, "==> the database of this run is %s\n", target.Database)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if *snapshot {
		if *out != finalSchema {
			fmt.Fprintln(os.Stderr, "schemadump: -snapshot has a fixed output path")
			os.Exit(2)
		}
		*out = "schema/snapshot.sql"
	}
	if err := runFinal(ctx, target, *pgBin, *out, *drop, *force, *snapshot); err != nil {
		fmt.Fprintf(os.Stderr, "schemadump: %v\n", err)
		os.Exit(1)
	}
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
		// migrations of the port would be applied to it. A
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
func pgDump(ctx context.Context, pgBin string, target target, snapshot bool) (string, error) {
	binary, err := pgDumpBinary(pgBin)
	if err != nil {
		return "", err
	}

	args := []string{"--no-owner", "--no-privileges"}
	if snapshot {
		args = append(args, "--inserts", "--exclude-table=public.misskey_go_migrations")
	} else {
		args = append(args, "--schema-only")
	}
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
		if strings.HasPrefix(line, "\\restrict ") || strings.HasPrefix(line, "\\unrestrict ") {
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
// two readers of it read that one string. The check is the proof that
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
