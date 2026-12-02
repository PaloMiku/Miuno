/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/frontend"
)

func newTestAssetsLoader(t *testing.T, dir string) *assetsLoader {
	t.Helper()
	return &assetsLoader{cfg: &config.Config{Frontend: config.FrontendConfig{Dir: dir}}}
}

func writeTestManifest(t *testing.T, dir, tree, entry string) {
	t.Helper()

	path := filepath.Join(dir, tree, "manifest.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create the tree of the manifest: %v", err)
	}
	body := `{"src/main.ts":{"file":"` + entry + `","isEntry":true}}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write the manifest: %v", err)
	}
}

func TestAssetsLoaderReadsTheBuildAgainWhenItChanges(t *testing.T) {
	dir := t.TempDir()
	writeTestManifest(t, dir, frontend.ViteDir, "old.js")

	loader := newTestAssetsLoader(t, dir)
	if got := loader.load().Files.EntryJS; got != "old.js" {
		t.Fatalf("entry of the first build = %q, want old.js", got)
	}

	writeTestManifest(t, dir, frontend.ViteDir, "new-build.js")

	// The time of the last change of the manifest is the part of the state
	// of the build that tells a build from the next one, and a file system
	// may keep the time of two writes that follow each other close enough
	// to look the same.
	path := filepath.Join(dir, frontend.ViteDir, "manifest.json")
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatalf("touch the manifest: %v", err)
	}

	if got := loader.load().Files.EntryJS; got != "new-build.js" {
		t.Fatalf("entry of the second build = %q, want new-build.js", got)
	}
}

func TestWriteBaseHTMLRevalidatesTheDocument(t *testing.T) {
	dir := t.TempDir()
	writeTestManifest(t, dir, frontend.ViteDir, "entry.js")

	service := &Service{assets: newTestAssetsLoader(t, dir)}
	body := `<html><script id="misskey_meta" data-generated-at="100"></script></html>`

	first := httptest.NewRecorder()
	service.writeBaseHTML(first, httptest.NewRequest(http.MethodGet, "/", nil), body)

	if got := first.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", got)
	}
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("the document carries no sign")
	}
	if first.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", first.Code, http.StatusOK)
	}
	if got := first.Body.String(); got != body {
		t.Errorf("body = %q, want %q", got, body)
	}

	second := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("If-None-Match", etag)
	service.writeBaseHTML(second, request, strings.Replace(body, `data-generated-at="100"`, `data-generated-at="200"`, 1))

	if second.Code != http.StatusNotModified {
		t.Errorf("status = %d, want %d", second.Code, http.StatusNotModified)
	}
	if second.Body.Len() != 0 {
		t.Errorf("body of the unchanged document = %q, want nothing", second.Body.String())
	}
}

func TestWriteBaseHTMLDoesNotStoreADocumentWithoutBuild(t *testing.T) {
	service := &Service{assets: newTestAssetsLoader(t, t.TempDir())}

	recorder := httptest.NewRecorder()
	service.writeBaseHTML(recorder, httptest.NewRequest(http.MethodGet, "/", nil), "<!doctype html>")

	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}
