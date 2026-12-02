/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"strings"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/discovery"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// TestTheTopicOfTheFeedIsTheNameOfAHashtag checks the topic the caller names.
//
// The topic is the name of a hashtag without the number sign, and the tags of
// the notes are written in small letters, so the name is written in small
// letters as well. A name of nothing narrows the feed to nothing, so that the
// feed of the whole of the instance is the one that is asked for, and a name
// that is longer than the column of the tags holds is a name of nothing.
func TestTheTopicOfTheFeedIsTheNameOfAHashtag(t *testing.T) {
	cases := []struct {
		name    string
		tag     string
		want    string
		wantErr bool
	}{
		{name: "a name in small letters", tag: "misskey", want: "misskey"},
		{name: "a name with a number sign", tag: "#misskey", want: "misskey"},
		{name: "a name in large letters", tag: "MissKey", want: "misskey"},
		{name: "a name with spaces around it", tag: "  misskey  ", want: "misskey"},
		{name: "a name of nothing", tag: ""},
		{name: "a name of nothing but a number sign", tag: "#"},
		{name: "a name of nothing but spaces", tag: "   "},
		{name: "a name that is too long", tag: strings.Repeat("a", maxTagLength+1), wantErr: true},
	}

	for _, caseOf := range cases {
		t.Run(caseOf.name, func(t *testing.T) {
			got, err := discoveryTag(caseOf.tag)
			if caseOf.wantErr {
				if err == nil {
					t.Fatalf("discoveryTag(%q) answered with no error", caseOf.tag)
				}
				return
			}
			if err != nil {
				t.Fatalf("discoveryTag(%q): %v", caseOf.tag, err)
			}
			if caseOf.want == "" {
				if got != nil {
					t.Fatalf("discoveryTag(%q) = %q, want no topic", caseOf.tag, *got)
				}
				return
			}
			if got == nil {
				t.Fatalf("discoveryTag(%q) answered with no topic", caseOf.tag)
			}
			if *got != caseOf.want {
				t.Fatalf("discoveryTag(%q) = %q, want %q", caseOf.tag, *got, caseOf.want)
			}
		})
	}
}

// TestTheFeedOfTheDiscoveryIsNamedByItsWords checks the words the caller names.
//
// The view names the order of the feed and the origin names the slice of the
// instance the notes come from, and a word that is none of them is refused,
// so that the feed of the instance is the one that is asked for.
func TestTheFeedOfTheDiscoveryIsNamedByItsWords(t *testing.T) {
	cases := []struct {
		name       string
		params     map[string]any
		wantView   discovery.View
		wantOrigin discovery.Origin
		wantErr    bool
	}{
		{
			name:       "nothing at all",
			params:     map[string]any{},
			wantView:   discovery.ViewHot,
			wantOrigin: discovery.OriginCombined,
		},
		{
			name:       "the newest notes of the whole instance",
			params:     map[string]any{"view": "latest", "origin": "combined"},
			wantView:   discovery.ViewLatest,
			wantOrigin: discovery.OriginCombined,
		},
		{
			name:       "the notes of this instance",
			params:     map[string]any{"view": "latest", "origin": "local"},
			wantView:   discovery.ViewLatest,
			wantOrigin: discovery.OriginLocal,
		},
		{
			name:       "the notes of the other instances",
			params:     map[string]any{"view": "hot", "origin": "remote"},
			wantView:   discovery.ViewHot,
			wantOrigin: discovery.OriginRemote,
		},
		{
			name:       "the notes the instance highlights",
			params:     map[string]any{"view": "featured"},
			wantView:   discovery.ViewFeatured,
			wantOrigin: discovery.OriginCombined,
		},
		{
			name:    "a view that is no view",
			params:  map[string]any{"view": "everything"},
			wantErr: true,
		},
		{
			name:    "an origin that is no origin",
			params:  map[string]any{"origin": "everywhere"},
			wantErr: true,
		},
		{
			name:    "a view that is no word",
			params:  map[string]any{"view": 7},
			wantErr: true,
		},
	}

	for _, caseOf := range cases {
		t.Run(caseOf.name, func(t *testing.T) {
			req := &api.Request{Params: api.Params(caseOf.params)}
			got, err := discoveryOptions(req)
			if caseOf.wantErr {
				if err == nil {
					t.Fatal("the feed of the discovery accepted a word that is none of its own")
				}
				return
			}
			if err != nil {
				t.Fatalf("read the options of the feed: %v", err)
			}
			if got.View != caseOf.wantView {
				t.Fatalf("the view of the feed is %q, want %q", got.View, caseOf.wantView)
			}
			if got.Origin != caseOf.wantOrigin {
				t.Fatalf("the origin of the feed is %q, want %q", got.Origin, caseOf.wantOrigin)
			}
		})
	}
}
