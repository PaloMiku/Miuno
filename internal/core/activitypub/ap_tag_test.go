/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import "testing"

// TestTheNameOfATopicIsReadTheWayTheTellingNamesIt checks that the name of
// a hashtag is read out of the mark that stands for it the way the telling
// of the upstream backend reads it.
//
// The upstream backend reads the name of a hashtag out of the telling
// `^#(.+)`, and the telling of the language of the runtime reads no line
// terminator, so the name of the topic ends before the first one of them,
// and a name that holds nothing behind the mark names no topic at all.
//
// Source: packages/backend/src/core/activitypub/models/tag.ts:14
func TestTheNameOfATopicIsReadTheWayTheTellingNamesIt(t *testing.T) {
	read := func(names ...string) []string {
		tags := make([]any, 0, len(names))
		for _, name := range names {
			tags = append(tags, IObject{
				"type": "Hashtag",
				"name": name,
			})
		}
		return ExtractApHashtags(tags)
	}

	topics := read("#Misskey")
	if len(topics) != 1 || topics[0] != "Misskey" {
		t.Errorf("the topic of the name that holds the mark is %v, want [Misskey]", topics)
	}
	if topics := read("Misskey"); len(topics) != 0 {
		t.Errorf("the topic of the name that holds no mark is %v, want none", topics)
	}
	if topics := read("#"); len(topics) != 0 {
		t.Errorf("the topic of the mark alone is %v, want none", topics)
	}
	if topics := read("##"); len(topics) != 1 || topics[0] != "#" {
		t.Errorf("the topic of the two marks is %v, want [#]", topics)
	}
	if topics := read("#Misskey\nnext"); len(topics) != 1 || topics[0] != "Misskey" {
		t.Errorf("the topic of the name that holds a line is %v, want [Misskey]", topics)
	}
	if topics := read("#\nnext"); len(topics) != 0 {
		t.Errorf("the topic of the line that follows the mark alone is %v, want none", topics)
	}
	if topics := read("#Misskey\rnext"); len(topics) != 1 || topics[0] != "Misskey" {
		t.Errorf("the topic of the name that holds the return of the carriage is %v, want [Misskey]", topics)
	}
	if topics := read("#Misskey\u2028next"); len(topics) != 1 || topics[0] != "Misskey" {
		t.Errorf("the topic of the name that holds the separator of the lines is %v, want [Misskey]", topics)
	}

	tags := []any{
		"not a topic",
		IObject{"type": "Mention", "href": "https://" + noteTestLoopHost + "/users/actor", "name": "#hashtag"},
		nil,
		IObject{"type": "Hashtag"},
		IObject{"type": "Hashtag", "name": "#real"},
	}
	if topics := ExtractApHashtags(tags); len(topics) != 1 || topics[0] != "real" {
		t.Errorf("the topics of the tags of every kind are %v, want [real]", topics)
	}
	if topics := ExtractApHashtags(nil); len(topics) != 0 {
		t.Errorf("the topics of the tags that are not there are %v, want none", topics)
	}
}
