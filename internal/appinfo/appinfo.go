/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package appinfo names the software of the port.
//
// The upstream backend keeps its name in the places that name the software of
// the instance: in the agent that it sends to the servers of the web, in the
// document of the NodeInfo and in the name of the module of it.
//
// The port keeps the name of the software of the upstream backend in the
// places that are a contract with the software of the upstream backend, and
// it writes the name of the port in the places that only name the port. The
// difference matters, so this package holds the name of the port and the
// version of it, and the code that names the port reads them from here.
package appinfo

import "fmt"

// Name is the name of the software of the port.
//
// The upstream backend writes "misskey" into the document of the NodeInfo and
// the name of the software of the instance of it. The port writes the name of
// the port, for the port is not the upstream backend.
//
// The name is never the name of the upstream backend in a place that a
// contract depends on: the vocabulary of the federation, the fields of the
// documents of the federation and the headers of the webhooks keep the names
// of the upstream backend, because the software of the other networks and the
// receivers of the webhooks know them and nothing else.
const Name = "Miuno"

// Version is the version of the software of the port.
//
// The build writes the version into the binary from the release tag of the
// repository (`scripts/version.sh`), so that the tag is the one place that
// names a release. A build that names none - `go run`, a test - says that it
// is a development build.
var Version = "0.0.1-dev"

// Commit is the full source commit of the build, or unknown for a build whose
// source does not carry commit metadata.
var Commit = "unknown"

// BuildInfo is the immutable identity exposed by the binary for operators and
// distribution checks.
type BuildInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

// CurrentBuild returns the identity written into this binary at build time.
func CurrentBuild() BuildInfo {
	return BuildInfo{Name: Name, Version: Version, Commit: Commit}
}

// UserAgent returns the agent that the instance sends to the servers of the
// web.
//
// The rules are the ones of the upstream backend, which writes the name of
// the software of the instance, the version of it and the address of it into
// the agent that it sends (packages/backend/src/config.ts).
//
// The agent must not hold the name of the upstream backend with a slash
// behind it, because the upstream backend refuses the call of a proxy that
// names it, so that the proxies of the media keep each other away.
func UserAgent(url string) string {
	if url == "" {
		return fmt.Sprintf("%s/%s", Name, Version)
	}
	return fmt.Sprintf("%s/%s (%s)", Name, Version, url)
}
