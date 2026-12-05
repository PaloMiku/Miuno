/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package metrics

import (
	"strings"
	"testing"
)

func TestCloseCodeOf(t *testing.T) {
	cases := map[int]string{
		1000: "1000",
		1009: "1009",
		1015: "1015",
		-1:   "none",
		1016: "other",
		3000: "other",
		4999: "other",
	}
	for code, want := range cases {
		if got := closeCodeOf(code); got != want {
			t.Errorf("closeCodeOf(%d) = %q, want %q", code, got, want)
		}
	}
}

func TestNoteLotteryWorkerOutcomesAreAvailableToScrapers(t *testing.T) {
	drawSuccessBefore := noteLotteryDrawSuccess.value.Value()
	drawFailureBefore := noteLotteryDrawFailure.value.Value()
	notificationSuccessBefore := noteLotteryNotificationSuccess.value.Value()
	notificationFailureBefore := noteLotteryNotificationFailure.value.Value()

	NoteLotteryDrawSucceeded()
	NoteLotteryDrawFailed()
	NoteLotteryNotificationDelivered()
	NoteLotteryNotificationFailed()

	if got := noteLotteryDrawSuccess.value.Value(); got != drawSuccessBefore+1 {
		t.Errorf("draw success count = %v, want %v", got, drawSuccessBefore+1)
	}
	if got := noteLotteryDrawFailure.value.Value(); got != drawFailureBefore+1 {
		t.Errorf("draw failure count = %v, want %v", got, drawFailureBefore+1)
	}
	if got := noteLotteryNotificationSuccess.value.Value(); got != notificationSuccessBefore+1 {
		t.Errorf("notification success count = %v, want %v", got, notificationSuccessBefore+1)
	}
	if got := noteLotteryNotificationFailure.value.Value(); got != notificationFailureBefore+1 {
		t.Errorf("notification failure count = %v, want %v", got, notificationFailureBefore+1)
	}

	document := string(Document())
	for _, sample := range []string{
		`miuno_note_lottery_draw_attempts_total{result="success"}`,
		`miuno_note_lottery_draw_attempts_total{result="failure"}`,
		`miuno_note_lottery_notification_deliveries_total{result="success"}`,
		`miuno_note_lottery_notification_deliveries_total{result="failure"}`,
	} {
		if !strings.Contains(document, sample) {
			t.Errorf("metrics document does not contain %q", sample)
		}
	}
}
