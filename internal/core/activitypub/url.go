/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"fmt"
	"strings"
)

// The marks that the class `URL` of the runtime of Node leaves alone in the
// path, in the query and in the fragment of an address.
//
// Source: packages/backend/src/core/MfmService.ts
const (
	pathSafeMarks     = "!#$%&'()*+,-./:;=?@[]_~|"
	querySafeMarks    = "!#$%&()*+,-./:;=?@[\\]^_`{|}~"
	fragmentSafeMarks = "!#$%&'()*+,-./:;=?@[\\]^_{|}~"
)

// normaliseURL writes an address of a page the way the class `URL` of the
// runtime of Node writes it.
//
// The upstream backend writes the address of a page with that class, and the
// class holds the rules of the standard of the addresses, which the package
// `net/url` of Go does not hold in the same way:
//
//   - the class writes the mark of the path behind the name of the host
//     when the address holds no path at all;
//   - the class writes the name of the host in small letters;
//   - the class leaves the port of the address out when it is the port of
//     the scheme of it;
//   - the class writes the marks that stand for a character of the path and
//     of the query and of the mark of the fragment;
//   - the class reads the steps of the path that stand for a step of it
//     out of the address, and it writes the step of the parent of it;
//   - the class reads the backslash of the address as the mark of the step
//     of the path.
//
// The port reads the address by itself, because the package `net/url` of Go
// throws when the address holds a mark of the percent that stands for
// nothing, while the class of the runtime of Node keeps the address.
//
// Source: packages/backend/src/core/MfmService.ts
func normaliseURL(raw string) (string, bool) {
	scheme, rest, ok := splitScheme(raw)
	if !ok {
		return "", false
	}

	out := scheme + ":"

	// The class of the runtime of Node knows the addresses that hold no
	// host as the addresses that hold no path at all.
	if !strings.HasPrefix(rest, "//") {
		return out + escapeQuery(rest), true
	}

	rest = rest[2:]

	authority := rest
	if index := strings.IndexAny(rest, "/?#"); index >= 0 {
		authority = rest[:index]
		rest = rest[index:]
	} else {
		rest = ""
	}

	userinfo := ""
	host := authority
	if index := strings.LastIndex(authority, "@"); index >= 0 {
		userinfo = authority[:index]
		host = authority[index+1:]
	}

	hostname := host
	port := ""
	if index := strings.LastIndex(host, ":"); index >= 0 && !strings.Contains(host[index+1:], "]") {
		hostname = host[:index]
		port = host[index+1:]
	}

	out += "//"

	if userinfo != "" {
		out += userinfo
		out += "@"
	}

	out += strings.ToLower(hostname)

	if port != "" && !isDefaultPort(scheme, port) {
		out += ":" + port
	}

	path, query, hasQuery, fragment, hasFragment := splitPathQueryFragment(rest)

	// The class of the runtime of Node reads the backslash of the path as
	// the mark of the step of it, because the standard of the addresses
	// knows no backslash.
	path = strings.ReplaceAll(path, "\\", "/")

	out += normalisePath(path)

	// The class of the runtime of Node writes the mark of the path behind
	// the name of the host when the address holds no path at all.
	if path == "" && strings.Contains(out, "//") {
		out += "/"
	}

	if hasQuery {
		out += "?" + escapeQuery(query)
	}

	if hasFragment {
		out += "#" + escapeFragment(fragment)
	}

	return out, true
}

// splitScheme reads the scheme of an address.
func splitScheme(raw string) (string, string, bool) {
	index := strings.Index(raw, ":")
	if index <= 0 {
		return "", raw, false
	}

	scheme := raw[:index]
	for i, ch := range scheme {
		switch {
		case ch >= 'a' && ch <= 'z':
		case ch >= 'A' && ch <= 'Z':
		case ch >= '0' && ch <= '9':
		case i > 0 && (ch == '+' || ch == '-' || ch == '.'):
		default:
			return "", raw, false
		}
	}

	return strings.ToLower(scheme), raw[index+1:], true
}

// splitPathQueryFragment reads the path, the query and the fragment of an
// address.
//
// The class `URL` of the runtime of Node reads the fragment of an address
// before its query, because the mark of the fragment ends the address.
//
// Source: packages/backend/src/core/MfmService.ts
func splitPathQueryFragment(rest string) (string, string, bool, string, bool) {
	fragment := ""
	hasFragment := false

	// The class of the runtime of Node reads the fragment of an address
	// before its query, because the mark of the fragment ends the address,
	// and the mark of the query that stands behind it is a part of the
	// fragment.
	if index := strings.Index(rest, "#"); index >= 0 {
		fragment = rest[index+1:]
		hasFragment = true
		rest = rest[:index]
	}

	query := ""
	hasQuery := false
	if index := strings.Index(rest, "?"); index >= 0 {
		query = rest[index+1:]
		hasQuery = true
		rest = rest[:index]
	}

	return rest, query, hasQuery, fragment, hasFragment
}

// normalisePath reads the steps of the path of an address that stand for a
// step of it out of it, and it writes the marks of the path the way the
// class `URL` of the runtime of Node writes them.
//
// The class of the runtime of Node reads the steps of the parent and of the
// current out of the path, and it leaves the marks of the path alone, such
// as the mark of the bar, and it writes the marks of the other characters
// of the ASCII in the hex of them.
//
// Source: packages/backend/src/core/MfmService.ts
func normalisePath(path string) string {
	if path == "" {
		return ""
	}

	steps := strings.Split(path, "/")
	out := make([]string, 0, len(steps))

	for i, step := range steps {
		switch step {
		case ".", "%2e", "%2E":
			// The class of the runtime of Node reads the step of the
			// current out of the path, unless it stands at the end of it.
			if i == len(steps)-1 {
				out = append(out, "")
			}
			continue
		case "..", "%2e%2e", "%2E%2E", "%2e.", ".%2e":
			// The class of the runtime of Node reads the step of the
			// parent out of the path.
			if len(out) > 1 {
				out = out[:len(out)-1]
			}
			if i == len(steps)-1 {
				out = append(out, "")
			}
			continue
		}
		out = append(out, escapePath(step))
	}

	return strings.Join(out, "/")
}

// escapePath escapes the characters of a step of the path the way the class
// `URL` of the runtime of Node escapes them.
//
// Source: packages/backend/src/core/MfmService.ts
func escapePath(step string) string {
	return escapeMarks(step, pathSafeMarks)
}

// escapeQuery escapes the characters of a query the way the class `URL` of
// the runtime of Node escapes them.
//
// Source: packages/backend/src/core/MfmService.ts
func escapeQuery(query string) string {
	return escapeMarks(query, querySafeMarks)
}

// escapeFragment escapes the characters of a fragment the way the class
// `URL` of the runtime of Node escapes them.
//
// Source: packages/backend/src/core/MfmService.ts
func escapeFragment(fragment string) string {
	return escapeMarks(fragment, fragmentSafeMarks)
}

// escapeMarks escapes the characters of a text that stand for themselves
// alone, and it writes the marks of the other characters of the ASCII in the
// hex of them.
//
// The class `URL` of the runtime of Node keeps the mark of the percent alone
// as well, and it keeps the escapes that were written already.
//
// Source: packages/backend/src/core/MfmService.ts
func escapeMarks(text string, safeMarks string) string {
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		ch := text[i]
		switch {
		case ch >= 'a' && ch <= 'z':
			out.WriteByte(ch)
		case ch >= 'A' && ch <= 'Z':
			out.WriteByte(ch)
		case ch >= '0' && ch <= '9':
			out.WriteByte(ch)
		case strings.IndexByte(safeMarks, ch) >= 0:
			out.WriteByte(ch)
		case ch == '%':
			out.WriteByte(ch)
		default:
			fmt.Fprintf(&out, "%%%02X", ch)
		}
	}
	return out.String()
}

// isDefaultPort reports whether a port is the port of a scheme.
//
// The class `URL` of the runtime of Node leaves the port of the address out
// when it is the port of the scheme of the address.
//
// Source: packages/backend/src/core/MfmService.ts
func isDefaultPort(scheme, port string) bool {
	switch scheme {
	case "http":
		return port == "80"
	case "https":
		return port == "443"
	case "ws":
		return port == "80"
	case "wss":
		return port == "443"
	case "ftp":
		return port == "21"
	}
	return false
}
