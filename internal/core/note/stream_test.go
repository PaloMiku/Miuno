/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package note

import "testing"

// TestVisitorMayReadPackedNote checks the setting of the instance against the
// notes of the instance and of the other instances.
func TestVisitorMayReadPackedNote(t *testing.T) {
	remoteHost := "remote.example"
	local := map[string]any{"user": map[string]any{"host": (*string)(nil)}}
	remotePointer := map[string]any{"user": map[string]any{"host": &remoteHost}}
	remoteText := map[string]any{"user": map[string]any{"host": remoteHost}}

	tests := []struct {
		name     string
		setting  string
		note     map[string]any
		expected bool
	}{
		{name: "none hides a local note", setting: "none", note: local},
		{name: "local shows a local note", setting: "local", note: local, expected: true},
		{name: "local hides a remote note", setting: "local", note: remotePointer},
		{name: "local hides a remote note of a text host", setting: "local", note: remoteText},
		{name: "all shows a remote note", setting: "all", note: remotePointer, expected: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := visitorMayReadPackedNote(test.setting, test.note)
			if err != nil {
				t.Fatalf("visitorMayReadPackedNote: %v", err)
			}
			if got != test.expected {
				t.Fatalf("visitorMayReadPackedNote(%q) = %v, want %v", test.setting, got, test.expected)
			}
		})
	}
}

// TestVisitorMayReadPackedNoteRefusesANoteWithoutAuthor checks that a packed
// note the port cannot read is not handed to a visitor.
func TestVisitorMayReadPackedNoteRefusesANoteWithoutAuthor(t *testing.T) {
	if _, err := visitorMayReadPackedNote("local", map[string]any{}); err == nil {
		t.Fatal("a packed note without an author was read")
	}
}
