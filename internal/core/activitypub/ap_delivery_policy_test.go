/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"testing"
	"time"
)

// TestTheHealthOfTheInboxIsWrittenOnceInTheWindow checks that the writes of
// the health of the inbox of one instance wait for the window between them,
// so that an instance of the federation that is busy with the activities of
// it writes the row of itself once in the window, and that the writes of the
// health of the instances of the federation wait for no other instance.
//
// Source: packages/backend/src/queue/processors/InboxProcessorService.ts:279
func TestTheHealthOfTheInboxIsWrittenOnceInTheWindow(t *testing.T) {
	policy := &SQLDeliveryPolicy{}

	if !policy.inboxHealthDue("busy.example") {
		t.Fatal("the first write of the health of the inbox of an instance is due")
	}
	if policy.inboxHealthDue("busy.example") {
		t.Fatal("the write that follows in the window waits for the next one")
	}
	if !policy.inboxHealthDue("quiet.example") {
		t.Fatal("the write of the health of the inbox of another instance is due")
	}

	policy.inboxHealthMu.Lock()
	policy.inboxHealthWritten["busy.example"] = time.Now().Add(-inboxHealthWindow - time.Minute)
	policy.inboxHealthMu.Unlock()

	if !policy.inboxHealthDue("busy.example") {
		t.Fatal("the write of the health of the inbox after the window is due")
	}
}
