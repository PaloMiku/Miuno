/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"testing"

	"github.com/PaloMiku/miuno/internal/core/meta"
)

func TestLocalStoreFollowsTheDurabilityPolicy(t *testing.T) {
	folder := t.TempDir()
	durable := localStoreOf(&meta.Meta{DriveFolder: folder}, "")
	if !durable.DurableWrites() {
		t.Fatal("the default settings chose the relaxed mode")
	}
	relaxed := localStoreOf(&meta.Meta{
		DriveFolder: folder, DriveAllowNonDurableWrites: true,
	}, "")
	if relaxed.DurableWrites() {
		t.Fatal("the explicit relaxed mode chose the durable mode")
	}
	if !localStoreOf(&meta.Meta{}, "").DurableWrites() {
		t.Fatal("missing settings chose the relaxed mode")
	}
}

func TestLocalStoreFollowsTheSettings(t *testing.T) {
	folder := t.TempDir()
	baseURL := "https://files.example"
	store := localStoreOf(&meta.Meta{
		DriveFolder: folder, DriveBaseURL: &baseURL,
	}, "https://miuno.example")

	if store.Folder() != folder {
		t.Fatalf("the folder is %q, want %q", store.Folder(), folder)
	}
	if got := store.URL("key"); got != baseURL+"/files/key" {
		t.Fatalf("the address of the file is %q", got)
	}
	if got := localStoreOf(&meta.Meta{DriveFolder: folder}, "https://miuno.example").URL("key"); got != "https://miuno.example/files/key" {
		t.Fatalf("the address without an override is %q", got)
	}
}
