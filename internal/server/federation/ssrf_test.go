/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
)

func TestTheFederationProxyRefusesAPrivateTarget(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	service := New(Options{Config: &config.Config{Proxy: server.URL}})
	client := service.federationClient(2 * time.Second)

	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:9/", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Do(context.Background(), request); err == nil {
		t.Fatal("the federation read an address of the machine through the proxy")
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("the proxy received %d requests, want none", got)
	}
}

func TestTheFederationProxyRefusesAPrivateRedirect(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Redirect(w, r, "http://127.0.0.1:9/", http.StatusFound)
	}))
	defer server.Close()

	service := New(Options{Config: &config.Config{Proxy: server.URL}})
	client := service.federationClient(2 * time.Second)

	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://1.1.1.1/", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Do(context.Background(), request); err == nil {
		t.Fatal("the federation followed a redirect to an address of the machine")
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("the proxy received %d requests, want 1", got)
	}
}
