/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notequery

import (
	"testing"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// TestVisitorMayRead checks the setting of the instance against the notes of
// the instance and of the other instances.
func TestVisitorMayRead(t *testing.T) {
	local := &sqlc.Note{}
	remoteHost := "remote.example"
	remote := &sqlc.Note{UserHost: &remoteHost}

	tests := []struct {
		name     string
		setting  string
		note     *sqlc.Note
		expected bool
	}{
		{name: "none hides a local note", setting: "none", note: local},
		{name: "none hides a remote note", setting: "none", note: remote},
		{name: "local shows a local note", setting: "local", note: local, expected: true},
		{name: "local hides a remote note", setting: "local", note: remote},
		{name: "all shows a local note", setting: "all", note: local, expected: true},
		{name: "all shows a remote note", setting: "all", note: remote, expected: true},
		{name: "an unknown setting reads every note", setting: "", note: remote, expected: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := VisitorMayRead(test.setting, test.note); got != test.expected {
				t.Fatalf("VisitorMayRead(%q) = %v, want %v", test.setting, got, test.expected)
			}
		})
	}
}
