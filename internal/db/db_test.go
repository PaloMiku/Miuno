/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package db

import "testing"

func TestSizePool(t *testing.T) {
	for _, tc := range []struct {
		name               string
		maxConns, minConns int32
		procs              int
		wantMax, wantMin   int32
	}{
		{"named bounds are kept", 20, 3, 1, 20, 3},
		{"negative minimum uses the default", 20, -1, 1, 20, 5},
		{"minimum above the maximum uses the default", 20, 21, 1, 20, 5},
		{"zero minimum uses the default", 20, 0, 1, 20, 5},
		{"default minimum is at least one", 2, 0, 1, 2, 1},
		{"minimum equal to the maximum is kept", 2, 2, 1, 2, 2},
		{"unspecified maximum follows the processors", 0, 0, 1, 8, 2},
		{"no processor still counts as one", 0, 0, 0, 8, 2},
		{"negative maximum follows the processors", -1, 0, 2, 16, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gotMax, gotMin := sizePool(tc.maxConns, tc.minConns, tc.procs)
			if gotMax != tc.wantMax || gotMin != tc.wantMin {
				t.Errorf("sizePool(%d, %d, %d) = (%d, %d), want (%d, %d)",
					tc.maxConns, tc.minConns, tc.procs, gotMax, gotMin, tc.wantMax, tc.wantMin)
			}
		})
	}
}
