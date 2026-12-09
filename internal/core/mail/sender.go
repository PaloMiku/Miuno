/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package mail

import "sync"

// The sender that the services of the instance use.
//
// The upstream backend hides the library that sends the mails behind its
// service, so that the tests of it may look at the mails that it sends. The
// port does the same, so that the tests of it may look at the mails that the
// instance sends.
var (
	senderMu sync.RWMutex
	sender   Sender = &SMTPSender{}
)

// currentSender returns the sender that the services of the instance use.
func currentSender() Sender {
	senderMu.RLock()
	defer senderMu.RUnlock()

	return sender
}
