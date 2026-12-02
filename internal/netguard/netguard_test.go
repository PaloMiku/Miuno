/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package netguard

import (
	"context"
	"net"
	"net/url"
	"testing"
)

// TestAllowsRefusesTheAddressesThatAreNotOfTheWeb checks the addresses the
// guard exists for.
//
// The addresses of the zero network and of the translation of the version 4
// reach the machine the instance runs on, although they are not loopback
// addresses, so they are the ones a guard that only reads the ranges of Go
// lets through.
func TestAllowsRefusesTheAddressesThatAreNotOfTheWeb(t *testing.T) {
	guard := New(nil)

	for _, address := range []string{
		"0.0.0.0",
		"0.0.0.1",
		"0.255.255.255",
		"127.0.0.1",
		"10.0.0.1",
		"169.254.169.254",
		"255.255.255.255",
		"::1",
		"64:ff9b::7f00:1",
		"100::1",
		"2001::1",
		"2001:db8::1",
		"2002:7f00:1::1",
		"fe80::1",
	} {
		if guard.Allows(net.ParseIP(address)) {
			t.Errorf("the guard lets %s through", address)
		}
	}
}

// TestAllowsTakesTheAddressesOfTheWeb checks that the guard does not refuse
// an address that the instance may read.
func TestAllowsTakesTheAddressesOfTheWeb(t *testing.T) {
	guard := New(nil)

	for _, address := range []string{
		"1.1.1.1",
		"93.184.216.34",
		"2606:4700:4700::1111",
	} {
		if !guard.Allows(net.ParseIP(address)) {
			t.Errorf("the guard refuses %s", address)
		}
	}
}

// TestAllowsTakesTheNetworksTheInstanceNames checks that a network the
// instance names is read even when it is one the guard refuses by default.
func TestAllowsTakesTheNetworksTheInstanceNames(t *testing.T) {
	guard := New([]string{"0.0.0.0/8", "192.168.1.0/24"})

	for _, address := range []string{"0.0.0.1", "192.168.1.10"} {
		if !guard.Allows(net.ParseIP(address)) {
			t.Errorf("the guard refuses the allowed address %s", address)
		}
	}

	if guard.Allows(net.ParseIP("192.168.2.1")) {
		t.Error("the guard lets an address outside the allowed network through")
	}
}

func TestAllowsRefusesAMissingAddress(t *testing.T) {
	guard := New(nil)
	if guard.Allows(nil) {
		t.Error("the guard lets a nil address through")
	}
	if guard.Allows(net.IP{1, 2, 3}) {
		t.Error("the guard lets an address that is not an address through")
	}
}

func TestValidateURL(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		name   string
		target string
		guard  *Guard
		ok     bool
	}{
		{name: "public v4", target: "http://1.1.1.1/", guard: New(nil), ok: true},
		{name: "public v6", target: "https://[2606:4700:4700::1111]/", guard: New(nil), ok: true},
		{name: "loopback", target: "http://127.0.0.1:8080/", guard: New(nil)},
		{name: "loopback v6", target: "http://[::1]/", guard: New(nil)},
		{name: "private", target: "http://10.0.0.1/", guard: New(nil)},
		{name: "metadata", target: "http://169.254.169.254/", guard: New(nil)},
		{name: "file", target: "file:///etc/passwd", guard: New(nil)},
		{name: "ftp", target: "ftp://1.1.1.1/", guard: New(nil)},
		{name: "no host", target: "http:///path", guard: New(nil)},
		{name: "allowed private", target: "http://127.0.0.1/", guard: New([]string{"127.0.0.1"}), ok: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target, err := url.Parse(tc.target)
			if err != nil {
				t.Fatalf("parse %q: %v", tc.target, err)
			}
			err = tc.guard.ValidateURL(ctx, target)
			if tc.ok && err != nil {
				t.Fatalf("ValidateURL(%q) = %v, want nil", tc.target, err)
			}
			if !tc.ok && err == nil {
				t.Fatalf("ValidateURL(%q) = nil, want a refusal", tc.target)
			}
		})
	}
}

func TestValidateURLChecksEveryResolvedAddress(t *testing.T) {
	guard := New(nil)
	mixed := []net.IPAddr{
		{IP: net.ParseIP("1.1.1.1")},
		{IP: net.ParseIP("127.0.0.1")},
	}
	if err := guard.validateIPs("mixed.example", mixed); err == nil {
		t.Error("a host that resolves to a public and a private address was accepted")
	}

	public := []net.IPAddr{
		{IP: net.ParseIP("1.1.1.1")},
		{IP: net.ParseIP("2606:4700:4700::1111")},
	}
	if err := guard.validateIPs("public.example", public); err != nil {
		t.Errorf("a host that resolves to public addresses was refused: %v", err)
	}

	if err := guard.validateIPs("empty.example", nil); err == nil {
		t.Error("a host that resolves to no address was accepted")
	}
}

func TestValidateHostRefusesAnEmptyHost(t *testing.T) {
	if err := New(nil).ValidateHost(context.Background(), ""); err == nil {
		t.Error("an empty host was accepted")
	}
}
