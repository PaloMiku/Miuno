/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package storage

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

func randomSuffix() (string, error) {
	var bytes [12]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", fmt.Errorf("%w: cannot create temporary object name: %v", ErrOperation, err)
	}
	return hex.EncodeToString(bytes[:]), nil
}
