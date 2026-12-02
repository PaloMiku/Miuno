/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "testing"

// TestTheCallerOfTheMachineIsKnownByItsAddress covers the addresses the first
// account of an instance may be made from: the machine the instance runs on
// holds the loopback addresses, and every other address is a caller of the
// network.
func TestTheCallerOfTheMachineIsKnownByItsAddress(t *testing.T) {
	cases := []struct {
		name    string
		address string
		want    bool
	}{
		{name: "the loopback of the version 4", address: "127.0.0.1:51234", want: true},
		{name: "the loopback of the version 6", address: "[::1]:51234", want: true},
		{name: "the name of the machine", address: "localhost:51234", want: true},
		{name: "the loopback of the version 4 without a port", address: "127.0.0.1", want: true},
		{name: "the loopback of the version 6 without a port", address: "::1", want: true},
		{name: "the name of the machine without a port", address: "localhost", want: true},
		{name: "an address of the network", address: "203.0.113.7:443", want: false},
		{name: "an address of the network without a port", address: "203.0.113.7", want: false},
		{name: "an address of the private network", address: "10.0.0.5:51234", want: false},
		{name: "an address of the private network without a port", address: "10.0.0.5", want: false},
		{name: "an address that is no address", address: "not-an-address", want: false},
		{name: "no address at all", address: "", want: false},
	}

	for _, caseOf := range cases {
		t.Run(caseOf.name, func(t *testing.T) {
			if got := callerOfTheMachine(caseOf.address); got != caseOf.want {
				t.Fatalf("callerOfTheMachine(%q) = %v, want %v", caseOf.address, got, caseOf.want)
			}
		})
	}
}
