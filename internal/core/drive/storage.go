/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/storage"
)

const defaultDriveFolder = "./files/"

// localStoreOf resolves the local store out of one snapshot of the settings.
//
// Every storage setting comes from the settings of the instance, so a change
// made through the administration reaches the next operation without a
// restart. The address of the instance is the base of the file URLs unless
// the settings name another one.
func localStoreOf(instance *meta.Meta, baseURL string) *storage.Local {
	folder := instance.DriveFolder
	if folder == "" {
		folder = defaultDriveFolder
	}
	if instance.DriveBaseURL != nil && *instance.DriveBaseURL != "" {
		baseURL = *instance.DriveBaseURL
	}
	return storage.NewLocalWithPolicy(folder, baseURL, !instance.DriveAllowNonDurableWrites)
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
