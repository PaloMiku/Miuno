/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federationmanifest_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/PaloMiku/miuno/internal/federationmanifest"
	"github.com/PaloMiku/miuno/internal/server"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/endpoints"
	"github.com/PaloMiku/miuno/internal/server/federation"
)

// recordingMux remembers the patterns that the federation registers on it.
type recordingMux struct {
	patterns []string
}

func (m *recordingMux) HandleFunc(pattern string, _ http.HandlerFunc) {
	m.patterns = append(m.patterns, pattern)
}

// The manifest of the federation is the list of the endpoints and of the paths
// that the instance serves for the federation. A list that the instance does
// not follow is a promise in a document, and a promise in a document is a
// promise that a reader cannot check.
//
// The endpoint of the manifest is an endpoint of the public API, and the
// registry of the instance holds every endpoint of it. An endpoint that the
// manifest names and the registry does not hold is an endpoint that the
// federation needs and the instance does not serve.
//
// The path of the manifest is a route of the instance. Three of them are the
// paths that the pages of the browser and the documents of the federation
// share, and the server of the instance serves them with one handler that
// asks the caller with the header `Accept` of the request; they are named by
// the prefixes that the server itself names, rather than by a list of this
// test, so that a path that moves is a path that moves in one place.
func TestTheManifestIsServed(t *testing.T) {
	registry := api.NewRegistry()
	endpoints.Register(registry)

	for _, name := range federationmanifest.FederatedEndpoints {
		if _, ok := registry.Lookup(name); !ok {
			t.Errorf("the endpoint %q is in the manifest of the federation and the instance does not serve it", name)
		}
	}

	mux := &recordingMux{}
	federation.New(federation.Options{}).Register(mux)

	served := make(map[string]bool, len(mux.patterns))
	for _, pattern := range mux.patterns {
		served[pattern] = true
	}

	for _, path := range federationmanifest.FederatedPaths {
		pattern := patternOf(path)
		if served[pattern] {
			continue
		}
		if isShared(path) {
			continue
		}
		t.Errorf("the path %q is in the manifest of the federation and the instance does not serve it", path)
	}
}

// The path of the manifest is written the way the upstream backend writes it,
// with the name of a parameter behind a colon, and the router of the instance
// writes it with the name of a parameter behind braces.
var parameter = regexp.MustCompile(`:([A-Za-z0-9_]+)`)

func patternOf(path string) string {
	return parameter.ReplaceAllString(path, "{$1}")
}

// isShared answers whether the path is one of the paths that the pages of the
// browser and the documents of the federation share.
func isShared(path string) bool {
	_, route, _ := strings.Cut(path, " ")
	for _, prefix := range []string{server.NotesPath, server.UsersPath, server.AcctPath} {
		if strings.HasPrefix(route, prefix) {
			return true
		}
	}
	return false
}
