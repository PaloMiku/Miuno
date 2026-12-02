/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
)

func TestClearBrowserCacheMatchesUpstream(t *testing.T) {
	handler := New(&config.Config{}).Handler()

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(method, "/api/clear-browser-cache", nil))

		if recorder.Code != http.StatusNoContent {
			t.Fatalf("%s status = %d, want 204", method, recorder.Code)
		}
		if got, want := recorder.Header().Get("Clear-Site-Data"), `"cache", "prefetchCache", "prerenderCache", "executionContexts"`; got != want {
			t.Errorf("%s Clear-Site-Data = %q, want %q", method, got, want)
		}
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, "/api/miuno/v1/client/cache", nil))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("native cache clear status = %d, want 204", recorder.Code)
	}
	if got, want := recorder.Header().Get("Clear-Site-Data"), `"cache", "prefetchCache", "prerenderCache", "executionContexts"`; got != want {
		t.Errorf("native cache clear Clear-Site-Data = %q, want %q", got, want)
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/miuno/v1/client/cache", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Errorf("native method GET status = %d, want 405", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, "/api/clear-browser-cache", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Errorf("method %s status = %d, want 405", http.MethodDelete, recorder.Code)
	}
}
