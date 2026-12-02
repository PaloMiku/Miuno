/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package antenna

import "testing"

// aNote returns a packed note of an account, with the fields the match reads.
func aNote(username string, host any, fields map[string]any) map[string]any {
	note := map[string]any{
		"userId": "note-author",
		"user": map[string]any{
			"id":       "note-author",
			"username": username,
			"host":     host,
		},
		"text":    "hello world",
		"fileIds": []string{},
	}
	for name, value := range fields {
		note[name] = value
	}
	return note
}

// rulesOf returns the rules the tests match against.
func rulesOf() *Rules {
	return &Rules{
		OwnerID:   "owner",
		Src:       SrcAll,
		Users:     map[string]bool{},
		Members:   map[string]bool{},
		localHost: "example.test",
	}
}

func TestTheWordsOfTheAntennaAreMatched(t *testing.T) {
	rules := rulesOf()
	rules.Keywords = [][]string{{"hello", "world"}}

	if !rules.Match(aNote("alice", nil, nil)) {
		t.Error("a note that holds both words of a group is not matched")
	}

	if rules.Match(aNote("alice", nil, map[string]any{"text": "hello"})) {
		t.Error("a note that holds one word of a group is matched")
	}

	// The words of a group have to be in the note, and a note that holds
	// the words of one group is enough.
	rules.Keywords = [][]string{{"goodbye", "moon"}, {"hello"}}
	if !rules.Match(aNote("alice", nil, nil)) {
		t.Error("a note that holds the words of the second group is not matched")
	}

	// A note of no word at all holds no keyword, and an antenna whose words
	// clean down to nothing watches every note.
	rules.Keywords = cleanGroups([][]string{{""}})
	if len(rules.Keywords) != 0 {
		t.Fatalf("the words of the antenna were not cleaned: %v", rules.Keywords)
	}
	if !rules.Match(aNote("alice", nil, map[string]any{"text": nil})) {
		t.Error("an antenna of no word kept a note of no word out")
	}

	// A note that holds no text holds none of the words of the antenna.
	rules.Keywords = [][]string{{"hello"}}
	if rules.Match(aNote("alice", nil, map[string]any{"text": nil, "cw": nil})) {
		t.Error("a note of no text matched the words of the antenna")
	}
}

func TestTheWordsAreComparedWithTheCaseOfTheAntenna(t *testing.T) {
	rules := rulesOf()
	rules.Keywords = [][]string{{"Hello"}}

	if !rules.Match(aNote("alice", nil, map[string]any{"text": "HELLO there"})) {
		t.Error("an antenna that is not case sensitive did not match another case")
	}

	rules.CaseSensitive = true
	if rules.Match(aNote("alice", nil, map[string]any{"text": "HELLO there"})) {
		t.Error("an antenna that is case sensitive matched another case")
	}
	if !rules.Match(aNote("alice", nil, map[string]any{"text": "a Hello there"})) {
		t.Error("an antenna that is case sensitive did not match the same case")
	}
}

func TestTheContentWarningIsOneWithTheText(t *testing.T) {
	rules := rulesOf()
	rules.Keywords = [][]string{{"warning"}}

	// The content warning is where the upstream match looks for the words
	// as well.
	if !rules.Match(aNote("alice", nil, map[string]any{"text": "hello", "cw": "warning"})) {
		t.Error("the word of the content warning did not match")
	}

	// A word that ends the text and begins the content warning is not one
	// word: the two are joined with a line break.
	rules.Keywords = [][]string{{"hellowarning"}}
	if rules.Match(aNote("alice", nil, map[string]any{"text": "hello", "cw": "warning"})) {
		t.Error("the text and the content warning were joined without a line break")
	}
}

func TestTheExcludedWordsKeepANoteOut(t *testing.T) {
	rules := rulesOf()
	rules.ExcludeKeywords = [][]string{{"spam"}}

	if rules.Match(aNote("alice", nil, map[string]any{"text": "hello spam"})) {
		t.Error("a note that holds an excluded word is matched")
	}
	if !rules.Match(aNote("alice", nil, nil)) {
		t.Error("a note that holds no excluded word is not matched")
	}
}

func TestAnAntennaOfTheNamedAccountsWatchesThem(t *testing.T) {
	rules := rulesOf()
	rules.Src = SrcUsers
	rules.Users = map[string]bool{"alice@example.test": true, "bob@other.test": true}

	if !rules.Match(aNote("alice", nil, nil)) {
		t.Error("a local account the antenna names is not matched")
	}
	// The address of a local account names the host of the instance, even
	// though the column keeps no host for it.
	if !rules.Match(aNote("alice", "example.test", nil)) {
		t.Error("a local account named with the host is not matched")
	}
	if !rules.Match(aNote("bob", "other.test", nil)) {
		t.Error("a remote account the antenna names is not matched")
	}
	if rules.Match(aNote("carol", nil, nil)) {
		t.Error("an account the antenna does not name is matched")
	}
}

func TestAnAntennaOfTheBlacklistWatchesEveryOtherAccount(t *testing.T) {
	rules := rulesOf()
	rules.Src = SrcUsersBlacklist
	rules.Users = map[string]bool{"bob@other.test": true}

	if rules.Match(aNote("bob", "other.test", nil)) {
		t.Error("an account of the blacklist is matched")
	}
	if !rules.Match(aNote("alice", nil, nil)) {
		t.Error("an account of the blacklist is the only one left out, and another one was not matched")
	}
}

func TestAnAntennaOfAListWatchesTheMembersOfTheList(t *testing.T) {
	rules := rulesOf()
	rules.Src = SrcList
	rules.Members = map[string]bool{"note-author": true}

	if !rules.Match(aNote("alice", nil, nil)) {
		t.Error("a note of a member of the list is not matched")
	}

	note := aNote("alice", nil, nil)
	note["userId"] = "another-author"
	if rules.Match(note) {
		t.Error("a note of an account that is not in the list is matched")
	}
}

func TestTheFlagsOfTheAntennaKeepTheNotesOut(t *testing.T) {
	rules := rulesOf()

	rules.WithFile = true
	if rules.Match(aNote("alice", nil, nil)) {
		t.Error("an antenna of the notes with a file matched a note without one")
	}
	if !rules.Match(aNote("alice", nil, map[string]any{"fileIds": []string{"file"}})) {
		t.Error("an antenna of the notes with a file did not match a note with one")
	}
	rules.WithFile = false

	rules.LocalOnly = true
	if rules.Match(aNote("bob", "other.test", nil)) {
		t.Error("an antenna of the accounts of the instance matched a remote account")
	}
	if !rules.Match(aNote("alice", nil, nil)) {
		t.Error("an antenna of the accounts of the instance did not match a local one")
	}
	rules.LocalOnly = false

	rules.ExcludeBots = true
	note := aNote("alice", nil, nil)
	note["user"].(map[string]any)["isBot"] = true
	if rules.Match(note) {
		t.Error("an antenna that leaves the bots out matched one")
	}
	if !rules.Match(aNote("alice", nil, nil)) {
		t.Error("an antenna that leaves the bots out did not match an account that is not one")
	}
	rules.ExcludeBots = false

	rules.ExcludeNotesInSensitiveChannel = true
	sensitive := aNote("alice", nil, map[string]any{
		"channelId": "channel",
		"channel":   map[string]any{"id": "channel", "isSensitive": true},
	})
	if rules.Match(sensitive) {
		t.Error("an antenna that leaves the sensitive channels out matched one")
	}
	if !rules.Match(aNote("alice", nil, nil)) {
		t.Error("an antenna that leaves the sensitive channels out did not match a note of no channel")
	}
	rules.ExcludeNotesInSensitiveChannel = false

	rules.WithReplies = false
	if rules.Match(aNote("alice", nil, map[string]any{"replyId": "note"})) {
		t.Error("an antenna of the notes without the replies matched one")
	}
	rules.WithReplies = true
	if !rules.Match(aNote("alice", nil, map[string]any{"replyId": "note"})) {
		t.Error("an antenna of the replies did not match one")
	}
}

func TestANoteOfNoAccountIsNotMatched(t *testing.T) {
	rules := rulesOf()

	if rules.Match(map[string]any{"text": "hello"}) {
		t.Error("a note without an author is matched")
	}
}
