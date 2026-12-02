/*
 * SPDX-FileCopyrightText: misskey-go contributors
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
// The page is the one of the upstream backend: it loads the reference of
// Scalar from the network and reads the description from the instance. The
// description is not cached by the page, because the cache of the document is
// the header of the answer of it.
const apiDocPage = `<!DOCTYPE html>
<html>
<head>
<meta charset="UTF-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>Miuno Misskey-compatible API</title>
</head>
<body>
<div id="app"></div>
<script id="api-reference" data-url="/api.json"></script>
<script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference@1.34.4/dist/browser/standalone.js"
	integrity="sha384-G1SJ/W8ltK2PRyDBPdQ+dNn/Stng93ZbqB8JsV+NkMenqwxiuUIgve0IXIpQHfId"
	crossorigin="anonymous"></script>
</body>
</html>
`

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

func (s *Server) serveAPIJSON(w http.ResponseWriter, _ *http.Request) {
	s.serveAPIDescription(w, &s.apiDoc, openapi.Write)
}

func (s *Server) serveNativeAPIJSON(w http.ResponseWriter, _ *http.Request) {
	s.serveAPIDescription(w, &s.nativeAPIDoc, openapi.WriteNative)
}

var nativeAPIDocPage = strings.NewReplacer(
	"Miuno Misskey-compatible API", "Miuno API",
	"/api.json", api.NativeBasePath+"/openapi.json",
).Replace(apiDocPage)

func (s *Server) serveAPIDoc(w http.ResponseWriter, _ *http.Request) {
	writeAPIDocPage(w, apiDocPage)
}

func (s *Server) serveNativeAPIDoc(w http.ResponseWriter, _ *http.Request) {
	writeAPIDocPage(w, nativeAPIDocPage)
}

func writeAPIDocPage(w http.ResponseWriter, page string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write([]byte(page))
}
