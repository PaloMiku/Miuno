/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import "testing"

func TestUploadPartLayout(t *testing.T) {
	cases := []struct {
		name      string
		totalSize int64
		part      int32
		wantParts int32
		wantSize  int64
		wantOK    bool
	}{
		{name: "empty file", totalSize: 0, part: 0, wantParts: 1, wantSize: 0, wantOK: true},
		{name: "first full part", totalSize: uploadPartSizeBytes, part: 0, wantParts: 1, wantSize: uploadPartSizeBytes, wantOK: true},
		{name: "last partial part", totalSize: uploadPartSizeBytes + 3, part: 1, wantParts: 2, wantSize: 3, wantOK: true},
		{name: "part beyond end", totalSize: uploadPartSizeBytes + 3, part: 2, wantParts: 2, wantOK: false},
		{name: "negative part", totalSize: 1, part: -1, wantParts: 1, wantOK: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := uploadPartCount(tc.totalSize); got != tc.wantParts {
				t.Fatalf("part count = %d, want %d", got, tc.wantParts)
			}
			got, ok := uploadPartSize(tc.totalSize, tc.part)
			if ok != tc.wantOK || got != tc.wantSize {
				t.Fatalf("part size = %d, %v, want %d, %v", got, ok, tc.wantSize, tc.wantOK)
			}
		})
	}
}
