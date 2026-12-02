/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package metrics

import "testing"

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
