/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// place is where a reader of the connection string reaches.
type place struct {
	Host     string
	Port     string
	User     string
	Database string
}

// placeOfTheDriver answers where the driver of the database reaches when it
// reads the connection string.
//
// The driver of the database is the reader of the tool that creates the
// database and takes it away.
func placeOfTheDriver(t *testing.T, dsn string) place {
	t.Helper()

	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("the driver of the database does not read %q: %v", dsn, err)
	}
	return place{
		Host:     config.Host,
		Port:     strconv.Itoa(int(config.Port)),
		User:     config.User,
		Database: config.Database,
	}
}

// placeOfTheDump answers where the client of the dump reaches when it reads
// the arguments the tool gives it.
//
// The client of the dump is the reader of the tool that writes the schema.
func placeOfTheDump(t *testing.T, args []string) place {
	t.Helper()

	values := map[string]string{}
	for i := 0; i+1 < len(args); i += 2 {
		values[args[i]] = args[i+1]
	}
	return place{
		Host:     values["-h"],
		Port:     values["-p"],
		User:     values["-U"],
		Database: values["-d"],
	}
}

// placeOfTheNode answers where the driver of the migrations of the upstream
// backend reaches when it reads the connection string.
//
// The driver of the node migrations is the reader of the tool that applies
// the migrations of the upstream backend. It reads a URL with a parser of
// its own: the authority of the URL is the part between the `//` and the
// path, the account is the part of the authority before the `@`, the port
// is the part of the authority after the `:`, and a host that is escaped is
// read as the directory it names.
//
// The library of the URL of Go does not read an escaped slash in the
// authority of a URL, so the URL of the node driver is read here and not
// with it.
func placeOfTheNode(t *testing.T, dsn string) place {
	t.Helper()

	rest, found := strings.CutPrefix(dsn, "postgres://")
	if !found {
		t.Fatalf("the driver of the node migrations does not read %q: it is not a URL", dsn)
	}
	authority, path, _ := strings.Cut(rest, "/")
	path, _, _ = strings.Cut(path, "?")

	user := ""
	if at := strings.LastIndex(authority, "@"); at >= 0 {
		name, err := url.PathUnescape(authority[:at])
		if err != nil {
			t.Fatalf("the driver of the node migrations does not read the account of %q: %v", dsn, err)
		}
		user = name
		authority = authority[at+1:]
	}

	host, port := authority, ""
	if colon := strings.LastIndex(authority, ":"); colon >= 0 {
		host, port = authority[:colon], authority[colon+1:]
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	host, err := url.PathUnescape(host)
	if err != nil {
		t.Fatalf("the driver of the node migrations does not read the server of %q: %v", dsn, err)
	}
	database, err := url.PathUnescape(path)
	if err != nil {
		t.Fatalf("the driver of the node migrations does not read the database of %q: %v", dsn, err)
	}

	return place{
		Host:     host,
		Port:     port,
		User:     user,
		Database: database,
	}
}

// TestTheThreeReadersLandOnTheSameTarget checks that the three readers of
// the connection string reach the same target.
//
// The tool reads the connection string three times, and each of the readers
// has defaults of its own for the values the connection string does not
// state: the client of the dump connects to the socket of the machine, and
// the two drivers connect to the loopback of the machine. Three readers that
// guess are three servers, and the tool drops the database of one of them
// and dumps the schema of another.
//
// Every shape of the connection string the tool supports is a shape all
// three readers read the same way, and the shape of the keyword style that
// names no host is one of them: it is the shape the connection string of
// the machine that says nothing has.
func TestTheThreeReadersLandOnTheSameTarget(t *testing.T) {
	// The environment of the machine must not decide the target of the
	// test: the connection string is what says where the connection goes.
	t.Setenv("PGHOST", "")
	t.Setenv("PGPORT", "")
	t.Setenv("PGUSER", "")
	t.Setenv("PGPASSWORD", "")
	t.Setenv("PGDATABASE", "")

	cases := []struct {
		name string
		dsn  string
		want place
	}{
		{
			name: "a URL",
			dsn:  "postgres://postgres@127.0.0.1:5432/postgres",
			want: place{"127.0.0.1", "5432", "postgres", "postgres"},
		},
		{
			name: "a URL without a port",
			dsn:  "postgres://postgres@127.0.0.1/postgres",
			want: place{"127.0.0.1", "5432", "postgres", "postgres"},
		},
		{
			name: "a keyword style connection string",
			dsn:  "host=127.0.0.1 port=5432 user=postgres dbname=postgres",
			want: place{"127.0.0.1", "5432", "postgres", "postgres"},
		},
		{
			name: "a keyword style connection string without a host",
			dsn:  "user=postgres dbname=postgres",
			want: place{"127.0.0.1", "5432", "postgres", "postgres"},
		},
		{
			name: "a keyword style connection string without a host and without an account",
			dsn:  "dbname=postgres",
			want: place{"127.0.0.1", "5432", "postgres", "postgres"},
		},
		{
			name: "a keyword style connection string that names a socket of a directory",
			dsn:  "host=/var/run/postgresql port=5432 user=postgres dbname=postgres",
			want: place{"/var/run/postgresql", "5432", "postgres", "postgres"},
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			resolved, err := resolveTarget(test.dsn)
			if err != nil {
				t.Fatalf("resolve %q: %v", test.dsn, err)
			}

			readers := map[string]place{
				"the driver of the database":        placeOfTheDriver(t, resolved.dsn()),
				"the client of the dump":            placeOfTheDump(t, resolved.dumpArgs()),
				"the driver of the node migrations": placeOfTheNode(t, resolved.nodeURL()),
			}
			for name, got := range readers {
				if got != test.want {
					t.Errorf("%s reaches %+v, the test expects %+v", name, got, test.want)
				}
			}

			// The tool checks that the connection string it works with says
			// the target it resolved, before it touches a database.
			if err := checkTarget(resolved); err != nil {
				t.Errorf("the self-check of %q: %v", test.dsn, err)
			}
		})
	}
}

// TestTheQueryOfTheURLCannotMoveTheTarget checks that the query of a URL
// does not say where the connection goes.
//
// The driver of the database reads the `dbname`, the `host`, the `port`, the
// `user` and the `password` of the query of a URL before the path and the
// authority of the URL, and the client of the dump reads the path and the
// authority. A query that says where the connection goes says it in two
// places, and two places are two servers: the tool would drop the database
// of one of them and dump the schema of another.
//
// The query says how the connection is made and not where it goes, so the
// settings of the connection stay in it.
func TestTheQueryOfTheURLCannotMoveTheTarget(t *testing.T) {
	t.Setenv("PGHOST", "")
	t.Setenv("PGPORT", "")
	t.Setenv("PGUSER", "")
	t.Setenv("PGPASSWORD", "")
	t.Setenv("PGDATABASE", "")

	const dsn = "postgres://postgres@127.0.0.1:5432/postgres" +
		"?dbname=victim&database=victim&host=10.255.255.1&port=5433&user=nobody&password=secret" +
		"&sslmode=disable"

	resolved, err := resolveTarget(dsn)
	if err != nil {
		t.Fatalf("resolve %q: %v", dsn, err)
	}

	want := place{"127.0.0.1", "5432", "postgres", "postgres"}
	got := placeOfTheDriver(t, resolved.dsn())
	if got != want {
		t.Errorf("the driver of the database reaches %+v, the test expects %+v", got, want)
	}
	got = placeOfTheDump(t, resolved.dumpArgs())
	if got != want {
		t.Errorf("the client of the dump reaches %+v, the test expects %+v", got, want)
	}
	got = placeOfTheNode(t, resolved.nodeURL())
	if got != want {
		t.Errorf("the driver of the node migrations reaches %+v, the test expects %+v", got, want)
	}

	if resolved.Settings.Get("sslmode") != "disable" {
		t.Errorf("the setting of the connection is %q, the test expects %q",
			resolved.Settings.Get("sslmode"), "disable")
	}
	if resolved.Settings.Get("dbname") != "" || resolved.Settings.Get("host") != "" {
		t.Errorf("the query of the URL kept the target of the connection: %v", resolved.Settings)
	}
}

// TestTheNameOfTheDatabaseIsGivenApart checks that the name of the database
// the tool works on replaces the name the connection string carries.
//
// The database of an instance is never the database the tool works on: the
// tool drops the database it is given with FORCE, and a connection string of
// a person may name the database of an instance.
func TestTheNameOfTheDatabaseIsGivenApart(t *testing.T) {
	t.Setenv("PGHOST", "")
	t.Setenv("PGPORT", "")
	t.Setenv("PGUSER", "")
	t.Setenv("PGPASSWORD", "")
	t.Setenv("PGDATABASE", "")

	resolved, err := resolveTarget("postgres://postgres@127.0.0.1:5432/misskey_go")
	if err != nil {
		t.Fatalf("resolve the connection string: %v", err)
	}
	if resolved.Database != "misskey_go" {
		t.Fatalf("the connection string names the database %q, the test expects %q",
			resolved.Database, "misskey_go")
	}

	resolved.Database = "miuno_schema_dump_regen"
	want := place{"127.0.0.1", "5432", "postgres", "miuno_schema_dump_regen"}
	got := placeOfTheDriver(t, resolved.dsn())
	if got != want {
		t.Errorf("the driver of the database reaches %+v, the test expects %+v", got, want)
	}
	got = placeOfTheDump(t, resolved.dumpArgs())
	if got != want {
		t.Errorf("the client of the dump reaches %+v, the test expects %+v", got, want)
	}
	got = placeOfTheNode(t, resolved.nodeURL())
	if got != want {
		t.Errorf("the driver of the node migrations reaches %+v, the test expects %+v", got, want)
	}
}

// TestTheQuotedValueOfTheKeywordFormIsRead checks that a value of the
// keyword style that is put in quotes is read as it is written.
//
// The client of PostgreSQL reads a value that is put in quotes without the
// quotes, and a backslash in it takes the character after it literally.
func TestTheQuotedValueOfTheKeywordFormIsRead(t *testing.T) {
	t.Setenv("PGHOST", "")
	t.Setenv("PGPORT", "")
	t.Setenv("PGUSER", "")
	t.Setenv("PGPASSWORD", "")
	t.Setenv("PGDATABASE", "")

	resolved, err := resolveTarget(`user=postgres password='a secret\'s' dbname=postgres`)
	if err != nil {
		t.Fatalf("resolve the connection string: %v", err)
	}
	if resolved.Password != "a secret's" {
		t.Errorf("the password is %q, the test expects %q", resolved.Password, "a secret's")
	}
	if resolved.User != "postgres" || resolved.Database != "postgres" {
		t.Errorf("the target is %q at %q, the test expects the account and the database of the connection string",
			resolved.User, resolved.Database)
	}
}

// TestTheTargetThatCannotBeReachedIsRefused checks that a target that no
// reader can reach is refused before the tool touches a database.
//
// The tool refuses to work on a target it cannot name, and it says why.
func TestTheTargetThatCannotBeReachedIsRefused(t *testing.T) {
	t.Setenv("PGHOST", "")
	t.Setenv("PGPORT", "")
	t.Setenv("PGUSER", "")
	t.Setenv("PGPASSWORD", "")
	t.Setenv("PGDATABASE", "")

	cases := []struct {
		name string
		dsn  string
	}{
		{
			name: "the connection string names several servers",
			dsn:  "host=10.0.0.1,10.0.0.2 port=5432 user=postgres dbname=postgres",
		},
		{
			name: "the connection string names a port that is not a port",
			dsn:  "host=127.0.0.1 port=not-a-port user=postgres dbname=postgres",
		},
		{
			name: "the connection string is not a connection string",
			dsn:  "host=127.0.0.1 nonsense",
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if _, err := resolveTarget(test.dsn); err == nil {
				t.Errorf("the target of %q was not refused", test.dsn)
			}
		})
	}
}
