/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package storage

import (
	"crypto/rand"
	"encoding/hex"
)

func randomSuffix() (string, error) {
	var bytes [12]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", operationError("storage", "create temporary object name", nil, err)
	}
	return hex.EncodeToString(bytes[:]), nil
}
