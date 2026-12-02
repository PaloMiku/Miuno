/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/endpoints"
)

// TestServeAPIJSON checks that the instance serves the description of its API.
func TestServeAPIJSON(t *testing.T) {
	registry := api.NewRegistry()
	endpoints.Register(registry)
	server := &Server{registry: registry}

	recorder := httptest.NewRecorder()
	server.serveAPIJSON(recorder, httptest.NewRequest(http.MethodGet, "/api.json", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("the status is %d", recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/json; charset=utf-8" {
		t.Errorf("the content type is %q", contentType)
	}

	var doc struct {
		OpenAPI string                     `json:"openapi"`
		Paths   map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &doc); err != nil {
		t.Fatalf("read the description: %v", err)
	}
	if doc.OpenAPI == "" {
		t.Error("the description names no version of the OpenAPI")
	}
	if _, ok := doc.Paths["/notes/create"]; !ok {
		t.Error("the description holds no notes/create")
	}
}

// TestServeAPIDoc checks that the instance serves the page of the description.
func TestServeAPIDoc(t *testing.T) {
	server := &Server{}

	recorder := httptest.NewRecorder()
	server.serveAPIDoc(recorder, httptest.NewRequest(http.MethodGet, "/api-doc", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("the status is %d", recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); contentType != "text/html; charset=utf-8" {
		t.Errorf("the content type is %q", contentType)
	}
	if recorder.Body.Len() == 0 {
		t.Error("the page is empty")
	}
}
