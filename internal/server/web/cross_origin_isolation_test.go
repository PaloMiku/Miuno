/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package web

import (
	"net/http/httptest"
	"testing"
)

func TestWriteBaseHTMLOmitsCrossOriginIsolation(t *testing.T) {
	recorder := httptest.NewRecorder()

	(&Service{}).writeBaseHTML(recorder, httptest.NewRequest("GET", "/", nil), "<!doctype html>")

	for _, header := range []string{
		"Cross-Origin-Opener-Policy",
		"Cross-Origin-Embedder-Policy",
	} {
		if got := recorder.Header().Get(header); got != "" {
			t.Errorf("%s = %q, want no value", header, got)
		}
	}
}
