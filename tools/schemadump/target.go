/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"fmt"
	"maps"
	"net"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
)

// target is where a connection points.
//
// The tool reads the connection string three times: the driver of the
// database reads it to reach the server, the client of the dump reads it to
// reach the server, and the driver of the migrations of the upstream backend
// reads it to reach the server. Each of those readers has defaults of its
// own for the values the connection string does not state, and those
// defaults are not the same: the client of the dump connects to the socket
// of the machine, and the two drivers connect to the loopback of the
// machine. Three readers that guess are three servers, and the tool drops
// the database of one of them and dumps the schema of another.
//
// The target is therefore resolved once, and every reader gets the values
// that come out of that one answer.
type target struct {
	// Host is the server, Port the port of it, User the account, Database
	// the database, and Password the password of the account.
	Host     string
	Port     string
	User     string
	Database string
	Password string

	// Settings are the settings of the connection that are not the target:
	// the mode of the TLS, the name of the application, the path of the
	// root certificate. They say how the connection is made and not where
	// it goes, and every reader gets them as well.
	Settings url.Values
}

// The defaults of the tool.
//
// They are the defaults of the client of PostgreSQL, with two exceptions.
// The server is the loopback of the machine and not the socket of the
// machine: the socket is a place of its own, and a reader that takes the
// socket and a reader that takes the loopback reach two servers. The
// account is `postgres` and not the account of the machine: the tool is a
// program of the development of the port, and the account of the machine is
// not an account of the database on every machine.
const (
	defaultHost     = "127.0.0.1"
	defaultPort     = "5432"
	defaultUser     = "postgres"
	defaultDatabase = "postgres"
)

// resolveTarget answers where a connection string points.
//
// The answer comes from three places, in this order: the connection string
// itself, the environment of the machine, and the defaults of the tool. The
// order is the one of the client of PostgreSQL: what the connection string
// says wins over what the environment says, and what the environment says
// wins over what the tool has of its own.
func resolveTarget(dsn string) (target, error) {
	resolved, err := parseConnectionString(dsn)
	if err != nil {
		return target{}, err
	}

	if resolved.Host == "" {
		resolved.Host = environment("PGHOST", defaultHost)
	}
	if resolved.Port == "" {
		resolved.Port = environment("PGPORT", defaultPort)
	}
	if resolved.User == "" {
		resolved.User = environment("PGUSER", defaultUser)
	}
	if resolved.Password == "" {
		resolved.Password = environment("PGPASSWORD", "")
	}
	if resolved.Database == "" {
		resolved.Database = environment("PGDATABASE", defaultDatabase)
	}

	if err := resolved.check(); err != nil {
		return target{}, err
	}
	return resolved, nil
}

// environment answers the value of the environment, or the fallback when the
// environment says nothing about it.
func environment(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

// check answers whether the target is a target that every reader can reach.
//
// The check is made before the tool touches a database: a target that no
// reader can reach is a target the tool would drop a database on that the
// dump does not read.
func (t target) check() error {
	if t.Host == "" {
		return fmt.Errorf("the connection string names no server")
	}
	if strings.Contains(t.Host, ",") {
		return fmt.Errorf(
			"the connection string names several servers (%q); the tool works on one server at a time", t.Host)
	}
	port, err := strconv.Atoi(t.Port)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("the connection string names the port %q, which is not a port", t.Port)
	}
	if t.User == "" {
		return fmt.Errorf("the connection string names no account")
	}
	if t.Database == "" {
		return fmt.Errorf("the connection string names no database")
	}
	return nil
}

// dsn returns the connection string of the target.
//
// The string is written in the keyword style (`host=… dbname=…`), which is
// the style of the client of PostgreSQL that says everything: the server,
// the port, the account, the password, the database, and the settings of
// the connection. Every reader of the connection string reads this one, and
// they cannot read different places out of it.
//
// The keyword style is the one that carries a server that is a socket of a
// directory: the authority of a URL cannot carry it, because the library of
// the URL does not read an escaped slash in the authority of a URL.
func (t target) dsn() string {
	pairs := []string{
		"host=" + quoteKeyword(t.Host),
		"port=" + quoteKeyword(t.Port),
		"user=" + quoteKeyword(t.User),
		"dbname=" + quoteKeyword(t.Database),
	}
	if t.Password != "" {
		pairs = append(pairs, "password="+quoteKeyword(t.Password))
	}
	for _, key := range slices.Sorted(maps.Keys(t.Settings)) {
		for _, value := range t.Settings[key] {
			pairs = append(pairs, key+"="+quoteKeyword(value))
		}
	}
	return strings.Join(pairs, " ")
}

// nodeURL returns the connection string of the driver of the migrations of
// the upstream backend.
//
// The driver of the node migrations reads a URL and not the keyword style.
// The URL is built out of the target, so it says the server, the port, the
// account, the password and the database of the target, and nothing else.
//
// A server that is a socket of a directory is written in the authority of
// the URL in the escaped form, which is the form that driver reads: it
// reads the authority of the URL, and a directory that is escaped is a
// directory.
func (t target) nodeURL() string {
	address := url.URL{
		Scheme:   "postgres",
		Host:     net.JoinHostPort(t.Host, t.Port),
		Path:     "/" + t.Database,
		RawQuery: t.Settings.Encode(),
	}
	if t.Password != "" {
		address.User = url.UserPassword(t.User, t.Password)
	} else if t.User != "" {
		address.User = url.User(t.User)
	}
	return address.String()
}

// quoteKeyword puts a value in quotes when it holds something the client of
// PostgreSQL would read otherwise.
//
// A value that holds a space, a quote, or a backslash is put in single
// quotes, and a backslash in it takes the character after it literally.
func quoteKeyword(value string) string {
	if value != "" && !strings.ContainsAny(value, " \t\n\r\v\f'\\") {
		return value
	}
	replacer := strings.NewReplacer("\\", "\\\\", "'", "\\'")
	return "'" + replacer.Replace(value) + "'"
}

// dumpArgs answers the arguments of the client of the dump.
//
// The client of the dump is told the server, the port, the account and the
// database of the target, and it is told nothing else: every value of the
// target is a value the tool resolved, and a value the client takes for
// itself is a value the client may take differently from the driver of the
// database.
func (t target) dumpArgs() []string {
	return []string{"-h", t.Host, "-p", t.Port, "-U", t.User, "-d", t.Database}
}

// parseConnectionString reads a connection string.
//
// Two forms are read: the URL form (`postgres://user:password@host:port/db`)
// and the keyword form (`host=… dbname=…`). The form is told by the
// beginning of the string.
//
// The target of the connection is read from the authority and the path of
// the URL, and from the keyword form. The query of the URL is read for the
// settings of the connection and not for the target: the driver of the
// database reads the `dbname`, the `host`, the `port`, the `user` and the
// `password` of the query before the path and the authority of the URL, and
// the client of the dump reads the path and the authority. A query that says
// where the connection goes says it in two places, and two places are two
// servers.
func parseConnectionString(dsn string) (target, error) {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		return parseURL(dsn)
	}
	return parseKeyword(dsn)
}

// parseURL reads a connection string that is written in the URL form.
func parseURL(dsn string) (target, error) {
	address, err := url.Parse(dsn)
	if err != nil {
		return target{}, fmt.Errorf("the connection string is not a URL: %w", err)
	}

	resolved := target{Settings: url.Values{}}
	if address.User != nil {
		resolved.User = address.User.Username()
		resolved.Password, _ = address.User.Password()
	}
	resolved.Host = unescapeHost(address.Hostname())
	resolved.Port = address.Port()
	resolved.Database = strings.TrimPrefix(address.Path, "/")

	for key, values := range address.Query() {
		if isTargetKey(key) {
			continue
		}
		resolved.Settings[key] = values
	}
	return resolved, nil
}

// parseKeyword reads a connection string that is written in the keyword form.
//
// The rules are the ones of the client of PostgreSQL: the key is a run of
// characters up to the `=`, the value is a run of characters up to a space,
// a backslash takes the character after it literally, and a value may be
// put in single quotes, where the backslash takes the quote after it
// literally as well.
func parseKeyword(dsn string) (target, error) {
	values, err := keywordValues(dsn)
	if err != nil {
		return target{}, err
	}

	resolved := target{Settings: url.Values{}}
	for key, value := range values {
		switch key {
		case "host":
			resolved.Host = value
		case "port":
			resolved.Port = value
		case "user":
			resolved.User = value
		case "password":
			resolved.Password = value
		case "dbname", "database":
			resolved.Database = value
		default:
			resolved.Settings.Set(key, value)
		}
	}
	return resolved, nil
}

// keywordValues reads the pairs of a connection string of the keyword form.
//
// A key that comes again is a key the client of PostgreSQL reads the last
// of: the pairs of a connection string are one answer, and the answer is
// the last one that was written.
func keywordValues(dsn string) (map[string]string, error) {
	values := map[string]string{}

	rest := strings.TrimLeft(dsn, " \t\n\r\v\f")
	for rest != "" {
		equals := strings.IndexRune(rest, '=')
		if equals < 0 {
			return nil, fmt.Errorf("the connection string is not a connection string: %q is not a pair", rest)
		}
		key := strings.Trim(rest[:equals], " \t\n\r\v\f")
		if key == "" {
			return nil, fmt.Errorf("the connection string is not a connection string: a pair has no name")
		}
		rest = strings.TrimLeft(rest[equals+1:], " \t\n\r\v\f")

		value, remaining, err := keywordValue(rest)
		if err != nil {
			return nil, err
		}
		rest = remaining
		values[key] = value
	}

	return values, nil
}

// keywordValue reads the value of a pair of the keyword form and answers
// with the value and with the rest of the connection string.
func keywordValue(rest string) (string, string, error) {
	if rest == "" {
		return "", "", nil
	}

	if rest[0] != '\'' {
		end := 0
		for ; end < len(rest); end++ {
			if isSpace(rest[end]) {
				break
			}
			if rest[end] == '\\' {
				end++
				if end == len(rest) {
					break
				}
			}
		}
		value, err := unescapeKeyword(rest[:end])
		if err != nil {
			return "", "", err
		}
		return value, strings.TrimLeft(rest[end:], " \t\n\r\v\f"), nil
	}

	quoted := rest[1:]
	end := 0
	for ; end < len(quoted); end++ {
		if quoted[end] == '\'' {
			break
		}
		if quoted[end] == '\\' {
			end++
			if end == len(quoted) {
				return "", "", fmt.Errorf("the connection string is not a connection string: a quoted value is not closed")
			}
		}
	}
	if end == len(quoted) {
		return "", "", fmt.Errorf("the connection string is not a connection string: a quoted value is not closed")
	}
	value, err := unescapeKeyword(quoted[:end])
	if err != nil {
		return "", "", err
	}
	return value, strings.TrimLeft(quoted[end+1:], " \t\n\r\v\f"), nil
}

// unescapeKeyword takes the backslashes out of a value of the keyword form.
//
// The backslash of the client of PostgreSQL takes the character after it
// literally, whatever that character is, and a backslash at the end of the
// value takes nothing and is taken away.
func unescapeKeyword(value string) (string, error) {
	if !strings.Contains(value, "\\") {
		return value, nil
	}

	var out strings.Builder
	out.Grow(len(value))
	for i := 0; i < len(value); i++ {
		if value[i] == '\\' {
			i++
			if i == len(value) {
				break
			}
		}
		out.WriteByte(value[i])
	}
	return out.String(), nil
}

// isSpace answers whether the byte is a space of the client of PostgreSQL.
func isSpace(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', '\v', '\f':
		return true
	}
	return false
}

// isTargetKey answers whether the key says where the connection goes.
//
// The keys of the target are the ones the three readers do not read in the
// same place: the driver of the database reads them out of the query of a
// URL before the path and the authority, and the client of the dump reads
// the path and the authority.
func isTargetKey(key string) bool {
	switch key {
	case "dbname", "database", "host", "port", "user", "password":
		return true
	}
	return false
}

// unescapeHost answers the host of the authority of a URL.
//
// The host of the authority of a URL is not unescaped by the library of the
// URL, and the host of a server that is a socket of a directory is written
// in the escaped form.
func unescapeHost(host string) string {
	if !strings.Contains(host, "%") {
		return host
	}
	unescaped, err := url.PathUnescape(host)
	if err != nil {
		return host
	}
	return unescaped
}
