/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package portmigrate

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestReachableCheckAsksNamedInstance covers the check against an instance that
// answers: the check tells the operator what the instance answered with.
func TestReachableCheckAsksNamedInstance(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/meta" {
			t.Errorf("the check asked for %q, want /api/meta", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	opts := Options{AllowedPrivateNetworks: []string{"127.0.0.1/32"}}
	check := verifyInstanceReachable(context.Background(), opts, server.URL)
	if !check.OK {
		t.Fatalf("the instance that answers was read as %q", check.Detail)
	}
}

// TestReachableCheckRefusesPrivateAddress covers the check against an address of
// the private network the instance allows nowhere: the drill reaches no service
// of the network of the operator unless the configuration names the network.
func TestReachableCheckRefusesPrivateAddress(t *testing.T) {
	var asked bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = true
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	check := verifyInstanceReachable(context.Background(), Options{}, server.URL)
	if check.OK {
		t.Fatal("the check read an address of a private network")
	}
	if asked {
		t.Error("the service of the private network was asked")
	}
	if !strings.Contains(check.Detail, "not a public one") {
		t.Errorf("the check says %q, want the refusal of the guard", check.Detail)
	}
}
