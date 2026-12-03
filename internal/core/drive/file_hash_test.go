/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"context"
	"crypto/md5" //nolint:gosec // The legacy Drive digest remains part of the API contract.
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestReadInfoCalculatesAndKeepsBothDigests(t *testing.T) {
	contents := []byte("miuno storage digest")
	path := filepath.Join(t.TempDir(), "digest.txt")
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatal(err)
	}

	info, err := (&Service{}).readInfo(context.Background(), path, "digest.txt", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantMD5 := md5.Sum(contents)
	wantSHA256 := sha256.Sum256(contents)
	if info.md5 != hex.EncodeToString(wantMD5[:]) {
		t.Errorf("MD5 = %q, want %x", info.md5, wantMD5)
	}
	if info.sha256 != hex.EncodeToString(wantSHA256[:]) {
		t.Errorf("SHA-256 = %q, want %x", info.sha256, wantSHA256)
	}
	if info.size != int64(len(contents)) {
		t.Errorf("size = %d, want %d", info.size, len(contents))
	}
}
