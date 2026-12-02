/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package urlpreview

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// TestTheReaderDoesNotUseTheProxyOfTheEnvironment checks that a reader with no
// proxy of its own opens the connection of the page it reads.
//
// The guard of the private networks reads the address of the connection, so a
// proxy the environment named would be the address it reads rather than the
// address of the page: a page of the machine would be read through the proxy.
func TestTheReaderDoesNotUseTheProxyOfTheEnvironment(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://proxy.example:3128")
	t.Setenv("HTTPS_PROXY", "http://proxy.example:3128")

	fetcher := newFetcher(Options{})
	transport, ok := fetcher.client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("the reader reads with the transport %T", fetcher.client.Transport)
	}

	if transport.Proxy != nil {
		t.Error("the reader reads through a proxy it was not given")
	}
	if transport.DialContext == nil {
		t.Error("the reader opens its connections without the guard of the private networks")
	}
}

func TestTheProxyModeRefusesAPrivateTarget(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	fetcher := newFetcher(Options{Proxy: server.URL, OperationTimeout: 2 * time.Second})
	if _, err := fetcher.get(context.Background(), "http://127.0.0.1:9/", anyAccept); err == nil {
		t.Fatal("the reader read an address of the machine through the proxy")
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("the proxy received %d requests, want none", got)
	}
}

func TestTheProxyModeRefusesAPrivateRedirect(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Redirect(w, r, "http://127.0.0.1:9/", http.StatusFound)
	}))
	defer server.Close()

	fetcher := newFetcher(Options{
		Proxy:            server.URL,
		FollowRedirects:  true,
		OperationTimeout: 2 * time.Second,
	})
	if _, err := fetcher.get(context.Background(), "http://1.1.1.1/", anyAccept); err == nil {
		t.Fatal("the reader followed a redirect to an address of the machine")
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("the proxy received %d requests, want 1", got)
	}
}
