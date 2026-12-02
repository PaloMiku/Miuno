/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// TestTheReaderDoesNotUseTheProxyOfTheEnvironment checks that a service with no
// proxy of its own opens the connection of the address it reads.
//
// The guard of the private networks reads the address of the connection, so a
// proxy the environment named would be the address it reads rather than the
// address of the picture: a request for an address of the machine would be sent
// through the proxy and would read the machine.
func TestTheReaderDoesNotUseTheProxyOfTheEnvironment(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://proxy.example:3128")
	t.Setenv("HTTPS_PROXY", "http://proxy.example:3128")

	service := NewService(Options{})
	transport, ok := service.client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("the service reads with the transport %T", service.client.Transport)
	}

	if transport.Proxy != nil {
		t.Error("the service reads through a proxy it was not given")
	}
	if transport.DialContext == nil {
		t.Error("the service opens its connections without the guard of the private networks")
	}
}

// TestTheReaderUsesTheProxyOfTheSetting checks that the service reads through
// the proxy the instance names.
func TestTheReaderUsesTheProxyOfTheSetting(t *testing.T) {
	service := NewService(Options{Proxy: "http://proxy.example:3128"})
	transport, ok := service.client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("the service reads with the transport %T", service.client.Transport)
	}

	if transport.Proxy == nil {
		t.Fatal("the service does not read through the proxy the instance names")
	}
	request, err := http.NewRequest(http.MethodGet, "https://example.com/", nil)
	if err != nil {
		t.Fatal(err)
	}
	target, err := transport.Proxy(request)
	if err != nil {
		t.Fatal(err)
	}
	if target == nil || target.String() != "http://proxy.example:3128" {
		t.Errorf("the service reads through %v", target)
	}
}

func TestTheProxyModeRefusesAPrivateTarget(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	service := NewService(Options{Proxy: server.URL, Timeout: 2 * time.Second})
	if _, err := service.Fetch(context.Background(), "http://127.0.0.1:9/"); err == nil {
		t.Fatal("the service read an address of the machine through the proxy")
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

	service := NewService(Options{Proxy: server.URL, Timeout: 2 * time.Second})
	if _, err := service.Fetch(context.Background(), "http://1.1.1.1/"); err == nil {
		t.Fatal("the service followed a redirect to an address of the machine")
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("the proxy received %d requests, want 1", got)
	}
}
