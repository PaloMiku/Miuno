/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"net/http"
	"strings"
	"sync"

	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/openapi"
)

// apiDocPage is the page that reads the description of the API.
//
// The page loads the reference of Scalar from the network and reads the
// description from the instance. The description is not cached by the page,
// because the cache of the document is the header of the answer of it.
const apiDocPage = `<!DOCTYPE html>
<html>
<head>
<meta charset="UTF-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>{{title}}</title>
</head>
<body>
<div id="app"></div>
<script id="api-reference" data-url="{{description}}"></script>
<script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference@1.34.4/dist/browser/standalone.js"
	integrity="sha384-G1SJ/W8ltK2PRyDBPdQ+dNn/Stng93ZbqB8JsV+NkMenqwxiuUIgve0IXIpQHfId"
	crossorigin="anonymous"></script>
</body>
</html>
`

var (
	// miunoAPIDocPage is the default API documentation of the instance, and
	// describes the Miuno v1 API.
	miunoAPIDocPage = strings.NewReplacer(
		"{{title}}", "Miuno API",
		"{{description}}", api.NativeBasePath+"/openapi.json",
	).Replace(apiDocPage)

	// misskeyAPIDocPage describes the Misskey-compatible API surface.
	misskeyAPIDocPage = strings.NewReplacer(
		"{{title}}", "Miuno Misskey-compatible API",
		"{{description}}", "/api.json",
	).Replace(apiDocPage)
)

// apiDocument caches one surface's description for the lifetime of the server.
type apiDocument struct {
	once sync.Once
	raw  []byte
	err  error
}

func (s *Server) serveAPIDescription(w http.ResponseWriter, doc *apiDocument, generate func(*api.Registry, string) ([]byte, error)) {
	doc.once.Do(func() {
		registry := s.registry
		if registry == nil {
			registry = api.Default
		}
		url := ""
		if s.cfg != nil {
			url = s.cfg.URL
		}
		doc.raw, doc.err = generate(registry, url)
	})

	if doc.err != nil {
		http.Error(w, "the description of the api is not available", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=600")
	_, _ = w.Write(doc.raw)
}

func (s *Server) serveAPIJSON(w http.ResponseWriter, r *http.Request) {
	if !s.allowRouteRequest(w, r, "api-doc", publicRouteLimitMax, publicRouteLimitWindow) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	s.serveAPIDescription(w, &s.apiDoc, openapi.Write)
}

func (s *Server) serveNativeAPIJSON(w http.ResponseWriter, r *http.Request) {
	if !s.allowRouteRequest(w, r, "api-doc", publicRouteLimitMax, publicRouteLimitWindow) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	s.serveAPIDescription(w, &s.nativeAPIDoc, openapi.WriteNative)
}

func (s *Server) serveAPIDoc(w http.ResponseWriter, r *http.Request) {
	if !s.allowRouteRequest(w, r, "api-doc", publicRouteLimitMax, publicRouteLimitWindow) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	writeAPIDocPage(w, miunoAPIDocPage)
}

func (s *Server) serveMisskeyAPIDoc(w http.ResponseWriter, r *http.Request) {
	if !s.allowRouteRequest(w, r, "api-doc", publicRouteLimitMax, publicRouteLimitWindow) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	writeAPIDocPage(w, misskeyAPIDocPage)
}

func writeAPIDocPage(w http.ResponseWriter, page string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write([]byte(page))
}
