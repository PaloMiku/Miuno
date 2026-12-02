/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/storage"
)

func NewStorage(cfg *config.Config) *storage.Local {
	folder, baseURL := "./files/", ""
	durable := true
	if cfg != nil {
		if cfg.Drive.Folder != "" {
			folder = cfg.Drive.Folder
		}
		baseURL = cfg.URL
		durable = !cfg.Drive.AllowNonDurableWrites
	}
	return storage.NewLocalWithPolicy(folder, baseURL, durable)
}

// NewKey returns a key of a new file.
//
// The rules are the ones of the upstream InternalStorageService, which names
// every file with a random identifier.
func NewKey() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("drive: read the random bytes: %w", err)
	}
	return hex.EncodeToString(buf[:]), nil
}
