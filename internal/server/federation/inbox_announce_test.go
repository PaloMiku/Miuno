/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
)

// TestTheSharingOfTheInstanceHoldsTheAddressAgainstTheSettings covers the
// question the sharing of a note asks before the note is read: the address of
// the sharing names the instance it belongs to, and the instance federates
// with its own address always, with an address that names nothing never, and
// with the address of another instance only when a database holds the
// settings that say so.
func TestTheSharingOfTheInstanceHoldsTheAddressAgainstTheSettings(t *testing.T) {
	cfg := &config.Config{URL: "http://miuno.example", Host: "miuno.example"}
	actions := &inboxActions{cfg: cfg}
	ctx := context.Background()

	if allowed, err := actions.federationAllowedURI(ctx, "https://miuno.example/activities/1"); err != nil || !allowed {
		t.Fatalf("the address of the instance was refused: allowed=%v err=%v", allowed, err)
	}
	if allowed, err := actions.federationAllowedURI(ctx, "https://blocked.example/activities/1"); err != nil || allowed {
		t.Fatalf("the address of another instance went through without a database: allowed=%v err=%v", allowed, err)
	}
	if allowed, err := actions.federationAllowedURI(ctx, "https:///activities/1"); err != nil || allowed {
		t.Fatalf("the address that names no instance went through: allowed=%v err=%v", allowed, err)
	}
}
