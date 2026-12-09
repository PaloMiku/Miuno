/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
)

// TestTheAvatarOfAnAccountOfThisInstanceIsNotTheUnknownAccount checks that the
// address of a mention of an account of this instance names that account.
//
// The client writes the address of a mention with the host of the instance,
// and the host carries the port when the address of the instance carries one.
// A server that reads the host of the settings alone answers with the picture
// of the unknown account for every account of the instance.
func TestTheAvatarOfAnAccountOfThisInstanceIsNotTheUnknownAccount(t *testing.T) {
	handler := New(&config.Config{URL: "http://localhost:5173", Host: "localhost"}).Handler()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/avatar/@satou@localhost:5173", nil))

	if recorder.Code == http.StatusFound && recorder.Header().Get("Location") == unknownUser {
		t.Fatal("the account of this instance was answered with the picture of the unknown account")
	}
}

// TestTheAvatarOfAnAccountOfAnotherInstanceIsTheUnknownAccount checks that an
// address that names another instance is not the address of an account of
// this one.
func TestTheAvatarOfAnAccountOfAnotherInstanceIsTheUnknownAccount(t *testing.T) {
	handler := New(&config.Config{URL: "http://localhost:5173", Host: "localhost"}).Handler()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/avatar/@satou@elsewhere.example", nil))

	if recorder.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", recorder.Code)
	}
	if got := recorder.Header().Get("Location"); got != unknownUser {
		t.Fatalf("Location = %q, want %q", got, unknownUser)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store: the picture of the unknown account may not outlive the account", got)
	}
}

// TestTheHostOfTheInstanceIsTheHostOfItsAddress checks that the name of the
// instance is read out of its address, with the port the address carries.
func TestTheHostOfTheInstanceIsTheHostOfItsAddress(t *testing.T) {
	if got := hostOfInstance(&config.Config{URL: "https://miuno.example:8443/", Host: "0.0.0.0"}); got != "miuno.example:8443" {
		t.Fatalf("host = %q, want the host of the address", got)
	}
	if got := hostOfInstance(&config.Config{URL: "not an address", Host: "localhost"}); got != "localhost" {
		t.Fatalf("host = %q, want the host of the settings", got)
	}
}
