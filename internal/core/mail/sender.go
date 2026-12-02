/*
 * SPDX-FileCopyrightText: misskey-go contributors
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

// SetSender sets the sender that the services of the instance use.
//
// A sender that is nil puts the sender of SMTP back.
func SetSender(s Sender) {
	senderMu.Lock()
	defer senderMu.Unlock()

	if s == nil {
		sender = &SMTPSender{}
		return
	}
	sender = s
}

// currentSender returns the sender that the services of the instance use.
func currentSender() Sender {
	senderMu.RLock()
	defer senderMu.RUnlock()

	return sender
}
