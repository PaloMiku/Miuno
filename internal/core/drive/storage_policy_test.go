/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
)

func TestNewStorageFollowsTheDurabilityPolicy(t *testing.T) {
	folder := t.TempDir()
	durable := NewStorage(&config.Config{Drive: config.DriveConfig{Folder: folder}})
	if !durable.DurableWrites() {
		t.Fatal("the default configuration chose the relaxed mode")
	}
	relaxed := NewStorage(&config.Config{Drive: config.DriveConfig{
		Folder: folder, AllowNonDurableWrites: true,
	}})
	if relaxed.DurableWrites() {
		t.Fatal("the explicit relaxed mode chose the durable mode")
	}
	if !NewStorage(nil).DurableWrites() {
		t.Fatal("a missing configuration chose the relaxed mode")
	}
}
