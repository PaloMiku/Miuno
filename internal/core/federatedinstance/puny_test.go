/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federatedinstance

import "testing"

func TestToPunyEncodesInternationalHostWithPort(t *testing.T) {
	got := ToPuny("bücher.example:8443")
	want := "xn--bcher-kva.example:8443"
	if got != want {
		t.Fatalf("ToPuny() = %q, want %q", got, want)
	}
}

func TestToPunyKeepsIPv6HostWithPort(t *testing.T) {
	got := ToPuny("[2001:db8::1]:8443")
	want := "[2001:db8::1]:8443"
	if got != want {
		t.Fatalf("ToPuny() = %q, want %q", got, want)
	}
}
