/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federatedinstance

import (
	"net/url"
	"strings"
)

// NormalizeRelayInbox returns the canonical form of a relay inbox URL.
//
// The scheme and host are case-insensitive, default ports are implied by the
// scheme, and an empty path names the root of the host. The path and query
// keep their case, because they may be case-sensitive.
func NormalizeRelayInbox(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return trimmed
	}

	parsed.Scheme = strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}

	port := parsed.Port()
	if port != "" {
		if (parsed.Scheme == "http" && port == "80") || (parsed.Scheme == "https" && port == "443") {
			port = ""
		}
	}
	if port == "" {
		parsed.Host = host
	} else {
		parsed.Host = host + ":" + port
	}

	if parsed.Path == "" {
		parsed.Path = "/"
		parsed.RawPath = ""
	}

	return parsed.String()
}

// SameRelayInbox reports whether two relay inbox addresses name the same
// inbox.
func SameRelayInbox(a, b string) bool {
	return NormalizeRelayInbox(a) == NormalizeRelayInbox(b)
}
