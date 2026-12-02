/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"net/http/httptest"
	"testing"
)

func TestSharedPathNegotiatesActivityStreamsProfile(t *testing.T) {
	for _, test := range []struct {
		name   string
		accept string
		html   bool
	}{
		{"ActivityStreams profile", `application/ld+json; profile="https://www.w3.org/ns/activitystreams"`, false},
		{"ActivityPub with charset", "application/activity+json; charset=utf-8", false},
		{"preferred ActivityStreams profile", `text/html;q=0.5, application/ld+json;profile="https://www.w3.org/ns/activitystreams";q=0.9`, false},
		{"ActivityStreams profile forbidden", `application/ld+json;profile="https://www.w3.org/ns/activitystreams";q=0, application/ld+json;q=0.9, text/html;q=0.5`, true},
		{"unrelated profile", `application/ld+json;profile="https://remote.example/unrelated", text/html`, true},
		{"browser", "text/html, */*;q=0.8", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("GET", "/users/x", nil)
			request.Header.Set("Accept", test.accept)
			if got := AcceptsHTML(request); got != test.html {
				t.Fatalf("AcceptsHTML(%q) = %t, want %t", test.accept, got, test.html)
			}
		})
	}
}

// TestTheKindOfTheDocumentFollowsThePreferenceOfTheCaller checks that the
// kind of the document of the federation follows the mark of the preference
// that the caller gave, and that the caller that named both kinds without a
// mark of the preference is answered with the one the instance prefers.
//
// The account of another instance that reads the documents of the instance
// names both kinds, and the instance answers with the streams of activities
// unless the caller asked for the vocabulary of the linked data with a
// higher mark of the preference.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func TestTheKindOfTheDocumentFollowsThePreferenceOfTheCaller(t *testing.T) {
	for _, test := range []struct {
		accept string
		linked bool
	}{
		{"application/activity+json, application/ld+json", false},
		{"application/ld+json, application/activity+json", false},
		{"application/ld+json;q=0.9, application/activity+json;q=0.5", true},
		{"application/ld+json", true},
		{`application/ld+json;profile="https://www.w3.org/ns/activitystreams"`, true},
		{"application/activity+json", false},
		{"*/*", false},
		{"", false},
	} {
		request := httptest.NewRequest("GET", "/users/x", nil)
		request.Header.Set("Accept", test.accept)
		if got := acceptsLDJSON(request); got != test.linked {
			t.Errorf("the caller of %q is answered with the vocabulary of the linked data: %v", test.accept, got)
		}
	}
}
