/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"errors"
	"net/http"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/notelottery"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

func TestNoteCreateLotteryErrorsHaveClientResponses(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		code       string
		statusCode int
	}{
		{"instance disabled", notelottery.ErrLotteryDisabled, "LOTTERY_DISABLED", http.StatusForbidden},
		{"role rejected", notelottery.ErrLotteryPolicyRejected, "LOTTERY_POLICY_REJECTED", http.StatusForbidden},
		{"active limit", notelottery.ErrLotteryLimitExceeded, "LOTTERY_LIMIT_EXCEEDED", http.StatusBadRequest},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := noteCreateError(test.err)
			var response *apierr.APIError
			if !errors.As(got, &response) {
				t.Fatalf("noteCreateError(%v) returned %T, want APIError", test.err, got)
			}
			if response.Code != test.code || response.StatusCode() != test.statusCode {
				t.Fatalf("API response is %s/%d, want %s/%d", response.Code, response.StatusCode(), test.code, test.statusCode)
			}
		})
	}
}
