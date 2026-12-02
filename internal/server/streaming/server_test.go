/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package streaming

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/ratelimit"
	"github.com/PaloMiku/miuno/internal/server/api"
)

func TestConnectionCounterBoundsTheInstance(t *testing.T) {
	counter := newConnectionCounter(2, 8)

	if !counter.acquire("a") || !counter.acquire("b") {
		t.Fatal("the seats of the instance were refused")
	}
	if counter.acquire("c") {
		t.Fatal("a seat beyond the limit of the instance was given")
	}

	counter.release("a")
	if !counter.acquire("c") {
		t.Fatal("the seat of the released connection was not given")
	}
}

func TestConnectionCounterBoundsTheAddress(t *testing.T) {
	counter := newConnectionCounter(8, 2)

	if !counter.acquire("a") {
		t.Fatal("the first seat of the address was refused")
	}
	if !counter.acquire("a") {
		t.Fatal("the second seat of the address was refused")
	}
	if counter.acquire("a") {
		t.Fatal("a seat beyond the limit of the address was given")
	}
	if !counter.acquire("b") {
		t.Fatal("another address found no seat")
	}

	counter.release("a")
	if !counter.acquire("a") {
		t.Fatal("the seat of the released connection of the address was not given")
	}
}

func TestConnectionCounterCountsAnEmptyAddressOnTheInstance(t *testing.T) {
	counter := newConnectionCounter(3, 1)

	for i := 0; i < 3; i++ {
		if !counter.acquire("") {
			t.Fatalf("seat %d of an address-less caller was refused", i+1)
		}
	}
	if counter.acquire("") {
		t.Fatal("the limit of the instance did not hold for an address-less caller")
	}
}

func TestAddressOfReadsTheAddressTheInstanceBelieves(t *testing.T) {
	server := &Server{clientAddress: func(*http.Request) string { return "198.51.100.7" }}
	request := httptest.NewRequest("GET", "/streaming", nil)
	request.RemoteAddr = "192.0.2.10:1234"

	if got := server.addressOf(request); got != "198.51.100.7" {
		t.Errorf("addressOf() = %q, want the believed address", got)
	}
}

func TestAddressOfFallsBackToTheConnection(t *testing.T) {
	server := &Server{}
	request := httptest.NewRequest("GET", "/streaming", nil)
	request.RemoteAddr = "192.0.2.10:1234"

	if got := server.addressOf(request); got != "192.0.2.10:1234" {
		t.Errorf("addressOf() = %q, want the address of the connection", got)
	}
}

func TestCheckHandshakeBoundsOneAddress(t *testing.T) {
	server := &Server{deps: &api.Deps{Limiter: ratelimit.NewLimiter()}}

	for i := 0; i < handshakeLimit; i++ {
		if decision := server.checkHandshake("192.0.2.10"); !decision.Allowed {
			t.Fatalf("handshake %d was refused", i+1)
		}
	}
	if decision := server.checkHandshake("192.0.2.10"); decision.Allowed {
		t.Error("the handshake after the limit was allowed")
	}
	if decision := server.checkHandshake("198.51.100.1"); !decision.Allowed {
		t.Error("the handshake of another address was refused")
	}
	if decision := server.checkHandshake(""); !decision.Allowed {
		t.Error("the handshake without an address was refused")
	}
}
