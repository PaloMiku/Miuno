/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package queue

import (
	"crypto/rand"
	"fmt"
)

// NewEventID returns a random identifier of an event.
//
// The upstream backend names the event of a webhook with the identifier of
// the library `randomUUID` of the runtime of Node, and the port names it the
// same way, so that the tools that read the queues of the two of them see
// the same kind of name.
func NewEventID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("queue: read random bytes: %w", err)
	}

	// The version four and the variant of the standard of the identifiers.
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16]), nil
}
