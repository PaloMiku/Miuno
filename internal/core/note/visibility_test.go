/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package note

import (
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// TestVisibleToFederationHonorsTheAuthorSettings checks that a public note is
// not served to the federation after the author hides it or makes it visible
// to the followers alone.
func TestVisibleToFederationHonorsTheAuthorSettings(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	old := mid.AID(now.Add(-2 * time.Hour))
	recent := mid.AID(now.Add(-30 * time.Minute))
	hiddenBefore := int32(now.Add(-time.Hour).Unix())
	followersBefore := int32(now.Add(-time.Hour).Unix())
	rollingHidden := int32(-3600)

	tests := []struct {
		name   string
		note   *sqlc.Note
		author *sqlc.User
		want   bool
	}{
		{
			name:   "a public note of an author with no setting",
			note:   &sqlc.Note{ID: recent, Visibility: "public"},
			author: &sqlc.User{},
			want:   true,
		},
		{
			name:   "a home note",
			note:   &sqlc.Note{ID: recent, Visibility: "home"},
			author: &sqlc.User{},
			want:   true,
		},
		{
			name:   "an older note the author hides",
			note:   &sqlc.Note{ID: old, Visibility: "public"},
			author: &sqlc.User{MakeNotesHiddenBefore: &hiddenBefore},
		},
		{
			name:   "an older note the author gives to the followers",
			note:   &sqlc.Note{ID: old, Visibility: "public"},
			author: &sqlc.User{MakeNotesFollowersOnlyBefore: &followersBefore},
		},
		{
			name:   "a recent note before the setting",
			note:   &sqlc.Note{ID: recent, Visibility: "public"},
			author: &sqlc.User{MakeNotesHiddenBefore: &hiddenBefore},
			want:   true,
		},
		{
			name:   "an older note the rolling setting hides",
			note:   &sqlc.Note{ID: old, Visibility: "public"},
			author: &sqlc.User{MakeNotesHiddenBefore: &rollingHidden},
		},
		{
			name:   "a note that stays on the instance",
			note:   &sqlc.Note{ID: recent, Visibility: "public", LocalOnly: true},
			author: &sqlc.User{},
		},
		{
			name:   "a note for the followers alone",
			note:   &sqlc.Note{ID: recent, Visibility: "followers"},
			author: &sqlc.User{},
		},
		{
			name:   "a note the author is missing",
			note:   &sqlc.Note{ID: recent, Visibility: "public"},
			author: nil,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := VisibleToFederation(test.note, test.author, now); got != test.want {
				t.Fatalf("VisibleToFederation() = %v, want %v", got, test.want)
			}
		})
	}
}
