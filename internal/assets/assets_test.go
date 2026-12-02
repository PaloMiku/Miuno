/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package assets

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestRevalidatedFileAsksTheInstance(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sw.js"), []byte("// sw"), 0o644); err != nil {
		t.Fatalf("write the file: %v", err)
	}

	recorder := httptest.NewRecorder()
	RevalidatedFile(os.DirFS(dir), "sw.js").ServeHTTP(
		recorder,
		httptest.NewRequest(http.MethodGet, "/sw.js", nil),
	)

	if got := recorder.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", got)
	}
	if got := recorder.Header().Get("ETag"); got == "" {
		t.Error("the file carries no sign")
	}
}
