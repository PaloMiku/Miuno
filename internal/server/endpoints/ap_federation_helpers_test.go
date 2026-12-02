/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/server/api"
)

func TestHostOfAddressWritesInternationalHostInPunycode(t *testing.T) {
	host, err := hostOfAddress("https://bücher.example:8443/users/alice")
	if err != nil {
		t.Fatal(err)
	}
	want := "xn--bcher-kva.example:8443"
	if host != want {
		t.Fatalf("hostOfAddress() = %q, want %q", host, want)
	}
}

func TestIsSelfHostOfRecognizesInternationalInstanceHost(t *testing.T) {
	req := &api.Request{Deps: &api.Deps{Config: &config.Config{URL: "https://bücher.example:8443"}}}
	if !isSelfHostOf(req, "xn--bcher-kva.example:8443") {
		t.Fatal("isSelfHostOf() refused the host of the instance")
	}
}
