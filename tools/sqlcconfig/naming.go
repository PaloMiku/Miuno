/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"strings"
)

// initialisms holds the abbreviations the rule of the naming writes in
// upper case.
//
// The list is the one of the Go Code Review Comments, with the three that
// the schema of the instance needs and the standard list does not have:
// `crc`, `cw` and `bw`.
var initialisms = map[string]bool{
	"acl": true, "api": true, "ascii": true, "bw": true, "crc": true,
	"cpu": true, "css": true, "crc32": true, "cw": true, "dns": true,
	"eof": true, "guid": true, "html": true, "http": true, "https": true,
	"id": true, "ip": true, "json": true, "lhs": true, "md5": true,
	"qps": true, "ram": true, "rhs": true, "rpc": true, "sha": true,
	"sla": true, "smtp": true, "sql": true, "ssh": true, "tcp": true,
	"tls": true, "ttl": true, "udp": true, "ui": true, "uid": true,
	"uri": true, "url": true, "utf8": true, "uuid": true, "vm": true,
	"xml": true, "xmpp": true, "xsrf": true, "xss": true,
}

// exceptions holds the columns whose name the rule does not produce.
//
// The two are here because the rule cannot see them. One column carries a
// name that is deliberately shorter than the column it names, and one
// column is a compound word written in lower case, which has no boundary
// for the rule to cut at.
var exceptions = map[string]string{
	"roleIdsThatCanBeUsedThisEmojiAsReaction": "RoleIDs",
	"publickey": "PublicKey",
}

// GoName returns the name of the Go field of a column.
//
// The name follows the Go convention of writing the abbreviations in upper
// case, which the compiler of the queries does not do: it cuts a name on
// the underscores only, and it knows one abbreviation, `id`. The rule
// reproduces every name the tree had before the compiler took the rows.
func GoName(column string) string {
	if name, ok := exceptions[column]; ok {
		return name
	}

	var out strings.Builder
	for _, segment := range segments(column) {
		lower := strings.ToLower(segment)
		switch {
		case initialisms[lower]:
			out.WriteString(strings.ToUpper(lower))
		case strings.HasSuffix(lower, "s") && initialisms[strings.TrimSuffix(lower, "s")]:
			// An abbreviation and its plural: `IDs`, `URLs`, `URIs`.
			out.WriteString(strings.ToUpper(strings.TrimSuffix(lower, "s")))
			out.WriteString("s")
		default:
			if base, digits, ok := splitDigits(lower); ok && initialisms[base] {
				// An abbreviation and a number: `CRC32`, `SHA256`.
				out.WriteString(strings.ToUpper(base))
				out.WriteString(digits)
				continue
			}
			out.WriteString(strings.ToUpper(segment[:1]))
			out.WriteString(segment[1:])
		}
	}
	return out.String()
}

// DefaultName returns the name the compiler of the queries gives a column
// when the configuration says nothing about it.
//
// It cuts the name on the underscores only, and it writes the part `id` in
// upper case. The rule of the naming has to differ from it for every
// column the configuration must carry.
func DefaultName(column string) string {
	var out strings.Builder
	for _, part := range strings.Split(column, "_") {
		if part == "" {
			continue
		}
		if part == "id" {
			out.WriteString("ID")
			continue
		}
		out.WriteString(strings.ToUpper(part[:1]))
		out.WriteString(part[1:])
	}
	return out.String()
}

// segments cuts a column name into its parts.
//
// The cut is on the camel case boundaries, so that `avatarId` is two parts
// and `followersCount` is two. A number at the end of a part stays with
// it, so that `crc32` is one part.
//
// The cut is the one of the pattern
// `[A-Z]+(?![a-z])|[A-Z][a-z0-9]*|[a-z0-9]+`, and it is written out here
// rather than compiled: the engine of the regular expressions of Go is
// RE2, and RE2 has no negative look ahead, so the pattern does not
// compile. The scanner below cuts exactly where the pattern cuts, and the
// test of the tool compares the two over every column of the schema.
//
// The one case that is worth naming: a run of upper case letters is one
// part, unless a lower case letter follows it, in which case the last
// letter of the run begins the part that follows it. `HTTPServer` is
// `HTTP` and `Server`, and not `HTTPS` and `erver`.
func segments(column string) []string {
	var out []string
	for i := 0; i < len(column); {
		switch c := column[i]; {
		case isUpper(c):
			end := i
			for end < len(column) && isUpper(column[end]) {
				end++
			}
			if end < len(column) && isLower(column[end]) {
				// The last letter of the run begins the part that
				// follows it, so the run is one letter shorter.
				if end-i > 1 {
					out = append(out, column[i:end-1])
					word := wordEnd(column, end)
					out = append(out, column[end-1:word])
					i = word
					continue
				}
				word := wordEnd(column, end)
				out = append(out, column[i:word])
				i = word
				continue
			}
			out = append(out, column[i:end])
			i = end
		case isLower(c) || isDigit(c):
			end := i
			for end < len(column) && (isLower(column[end]) || isDigit(column[end])) {
				end++
			}
			out = append(out, column[i:end])
			i = end
		default:
			// A character that belongs to no part: the underscore of
			// the columns of the charts of the upstream backend.
			i++
		}
	}
	return out
}

// wordEnd returns the end of the run of lower case letters and digits that
// begins at the given place.
func wordEnd(column string, from int) int {
	end := from
	for end < len(column) && (isLower(column[end]) || isDigit(column[end])) {
		end++
	}
	return end
}

// isUpper reports whether the byte is an upper case letter of ASCII.
func isUpper(c byte) bool { return c >= 'A' && c <= 'Z' }

// isLower reports whether the byte is a lower case letter of ASCII.
func isLower(c byte) bool { return c >= 'a' && c <= 'z' }

// isDigit reports whether the byte is a digit of ASCII.
func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// splitDigits splits a segment into its letters and its trailing digits.
func splitDigits(segment string) (string, string, bool) {
	end := len(segment)
	for end > 0 && segment[end-1] >= '0' && segment[end-1] <= '9' {
		end--
	}
	if end == len(segment) || end == 0 {
		return "", "", false
	}
	return segment[:end], segment[end:], true
}
