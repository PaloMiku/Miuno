/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"encoding/json"
	"testing"
	"time"
)

// TestTheAudienceOfTheDocumentOfANoteFollowsTheVisibilityOfIt checks that
// the fields `to` and `cc` of the document of a note hold the accounts that
// may read the note, the way the visibility of the note tells it.
//
// The upstream backend holds the fields of the audience of a note as lists
// from the moment it declares them, so a note for the users it names holds
// an empty list in the field `cc` of it: a reader of the documents of the
// federation that reads no list out of nothing would miss the audience of
// the note.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts (renderNote)
func TestTheAudienceOfTheDocumentOfANoteFollowsTheVisibilityOfIt(t *testing.T) {
	remote := "https://remote.example/users/bob"

	tests := []struct {
		visibility string
		to         []string
		cc         []string
	}{
		{
			visibility: "public",
			to:         []string{PublicCollection},
			cc:         []string{"https://miuno.example/users/user1/followers", remote},
		},
		{
			visibility: "home",
			to:         []string{"https://miuno.example/users/user1/followers"},
			cc:         []string{PublicCollection, remote},
		},
		{
			visibility: "followers",
			to:         []string{"https://miuno.example/users/user1/followers"},
			cc:         []string{remote},
		},
		{
			visibility: "specified",
			to:         []string{remote},
			cc:         []string{},
		},
	}

	for _, test := range tests {
		renderer := &Renderer{InstanceURL: "https://miuno.example", Host: "miuno.example"}
		note := &Note{
			ID:         "note1",
			UserID:     "user1",
			Published:  time.Now(),
			Text:       "hello",
			Visibility: test.visibility,
			MentionedRemoteUsers: []RemoteUser{
				{URI: remote},
			},
		}

		document, err := renderer.RenderNote(note)
		if err != nil {
			t.Fatalf("write the document of the note of the visibility %s: %v", test.visibility, err)
		}

		// The fields of the audience are read out of the JSON of the
		// document, because the empty list and nothing are written out
		// differently and a reader of the document tells them apart.
		raw, err := MarshalDocument(document)
		if err != nil {
			t.Fatalf("write the JSON of the note of the visibility %s: %v", test.visibility, err)
		}
		var audience map[string]any
		if err := json.Unmarshal(raw, &audience); err != nil {
			t.Fatalf("read the JSON of the note of the visibility %s: %v", test.visibility, err)
		}

		if got := audienceOf(t, audience, "to", test.visibility); !equalAudience(got, test.to) {
			t.Fatalf("the note of the visibility %s holds the note for %v, want %v", test.visibility, got, test.to)
		}
		if got := audienceOf(t, audience, "cc", test.visibility); !equalAudience(got, test.cc) {
			t.Fatalf("the note of the visibility %s mentions %v besides the note, want %v", test.visibility, got, test.cc)
		}
	}
}

// audienceOf reads a field of the audience out of the JSON of a document,
// and it tells the test that the field is gone when it holds nothing.
func audienceOf(t *testing.T, document map[string]any, field, visibility string) []string {
	t.Helper()

	value, ok := document[field]
	if !ok {
		t.Fatalf("the note of the visibility %s holds no field %s", visibility, field)
	}
	if value == nil {
		return nil
	}

	addresses, ok := value.([]any)
	if !ok {
		t.Fatalf("the field %s of the note of the visibility %s holds no list", field, visibility)
	}

	out := make([]string, 0, len(addresses))
	for _, address := range addresses {
		text, ok := address.(string)
		if !ok {
			t.Fatalf("the field %s of the note of the visibility %s holds an address that is no text", field, visibility)
		}
		out = append(out, text)
	}
	return out
}

// equalAudience tells whether two lists of the audience hold the same
// addresses in the same order, and tells a list that holds nothing from one
// that is gone.
func equalAudience(got, want []string) bool {
	if (got == nil) != (want == nil) {
		return false
	}
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// TestTheAudienceOfTheSharingOfANoteFollowsTheVisibilityOfIt checks that the
// fields `to` and `cc` of the activity of a sharing hold the audience of the
// sharing, and that the sharing of a note of the followers of the account
// holds an empty list in the field `cc` of it rather than nothing.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts (renderAnnounce)
func TestTheAudienceOfTheSharingOfANoteFollowsTheVisibilityOfIt(t *testing.T) {
	tests := []struct {
		visibility string
		to         []string
		cc         []string
	}{
		{
			visibility: "public",
			to:         []string{PublicCollection},
			cc:         []string{"https://miuno.example/users/user1/followers"},
		},
		{
			visibility: "home",
			to:         []string{"https://miuno.example/users/user1/followers"},
			cc:         []string{PublicCollection},
		},
		{
			visibility: "followers",
			to:         []string{"https://miuno.example/users/user1/followers"},
			cc:         []string{},
		},
	}

	for _, test := range tests {
		renderer := &Renderer{InstanceURL: "https://miuno.example", Host: "miuno.example"}
		note := &Note{
			ID:         "note1",
			UserID:     "user1",
			Published:  time.Now(),
			Visibility: test.visibility,
		}

		activity, err := renderer.RenderAnnounce("https://miuno.example/notes/target", note)
		if err != nil {
			t.Fatalf("write the sharing of the note of the visibility %s: %v", test.visibility, err)
		}

		raw, err := MarshalDocument(activity)
		if err != nil {
			t.Fatalf("write the JSON of the sharing of the visibility %s: %v", test.visibility, err)
		}
		var audience map[string]any
		if err := json.Unmarshal(raw, &audience); err != nil {
			t.Fatalf("read the JSON of the sharing of the visibility %s: %v", test.visibility, err)
		}

		if got := audienceOf(t, audience, "to", test.visibility); !equalAudience(got, test.to) {
			t.Fatalf("the sharing of the visibility %s holds the sharing for %v, want %v", test.visibility, got, test.to)
		}
		if got := audienceOf(t, audience, "cc", test.visibility); !equalAudience(got, test.cc) {
			t.Fatalf("the sharing of the visibility %s mentions %v besides the sharing, want %v", test.visibility, got, test.cc)
		}
	}

	// The sharing of a note that only the users it names may read is not
	// written at all.
	renderer := &Renderer{InstanceURL: "https://miuno.example", Host: "miuno.example"}
	note := &Note{ID: "note1", UserID: "user1", Published: time.Now(), Visibility: "specified"}
	if _, err := renderer.RenderAnnounce("https://miuno.example/notes/target", note); err == nil {
		t.Fatalf("the sharing of the note for the users it names was written")
	}
}
