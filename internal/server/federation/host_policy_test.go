/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
)

func TestHostOfAddressWritesInternationalHostInPunycode(t *testing.T) {
	got := hostOfAddress("https://bücher.example:8443/users/alice")
	want := "xn--bcher-kva.example:8443"
	if got != want {
		t.Fatalf("hostOfAddress() = %q, want %q", got, want)
	}
}

func TestFederationAllowsHostRecognizesInternationalInstanceHost(t *testing.T) {
	service := &Service{cfg: &config.Config{URL: "https://bücher.example:8443"}}
	if !service.federationAllowsHost("xn--bcher-kva.example:8443") {
		t.Fatal("federationAllowsHost() refused the host of the instance")
	}
}

func TestEnqueueInboxActivityDropsUnfederatedActorWithoutQueue(t *testing.T) {
	service := &Service{
		cfg:    &config.Config{URL: "https://miuno.example"},
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	activity := activitypub.IObject{
		"actor": "https://blocked.example/users/alice",
	}

	if err := service.enqueueInboxActivity(context.Background(), nil, activity); err != nil {
		t.Fatalf("enqueueInboxActivity() = %v, want blocked activity to be dropped", err)
	}
}
