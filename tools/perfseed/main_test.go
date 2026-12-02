package main

import (
	"reflect"
	"testing"
	"time"
)

func TestApplyPreset(t *testing.T) {
	tests := []struct {
		name               string
		users, remote, npu int
		follows, tokens    int
	}{
		{name: "small", users: 100, remote: 1000, npu: 100, follows: 20, tokens: 100},
		{name: "medium", users: 1000, remote: 10000, npu: 100, follows: 20, tokens: 256},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			opts := options{}
			if err := applyPreset(&opts, test.name); err != nil {
				t.Fatal(err)
			}
			if opts.users != test.users || opts.remoteUsers != test.remote || opts.notesPerUser != test.npu || opts.follows != test.follows || opts.writerTokens != test.tokens {
				t.Fatalf("preset = users:%d remote:%d notes/user:%d follows:%d tokens:%d", opts.users, opts.remoteUsers, opts.notesPerUser, opts.follows, opts.writerTokens)
			}
		})
	}
	if err := applyPreset(&options{}, "large"); err == nil {
		t.Fatal("unsupported large preset unexpectedly succeeded")
	}
}

func TestSyntheticIDsAndFollowGraphAreDeterministic(t *testing.T) {
	opts := options{users: 100, remoteUsers: 1000, follows: 20, seed: 20261129}
	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	localA, remoteA := accountIDs(opts, base)
	localB, remoteB := accountIDs(opts, base)
	if !reflect.DeepEqual(localA, localB) || !reflect.DeepEqual(remoteA, remoteB) {
		t.Fatal("account IDs changed for the same inputs")
	}
	seen := make(map[string]bool, len(localA)+len(remoteA))
	for _, id := range append(localA, remoteA...) {
		if len(id) != 16 || seen[id] {
			t.Fatalf("invalid or duplicate deterministic account ID %q", id)
		}
		seen[id] = true
	}

	followingA, followersA, outgoingA, edgesA := buildFollowGraph(opts)
	followingB, followersB, outgoingB, edgesB := buildFollowGraph(opts)
	if !reflect.DeepEqual(followingA, followingB) || !reflect.DeepEqual(followersA, followersB) || !reflect.DeepEqual(outgoingA, outgoingB) || !reflect.DeepEqual(edgesA, edgesB) {
		t.Fatal("follow graph changed for the same seed")
	}
	if len(edgesA) != opts.users*opts.follows {
		t.Fatalf("got %d follow edges, want %d", len(edgesA), opts.users*opts.follows)
	}
	for user, count := range followingA {
		if count != opts.follows {
			t.Fatalf("user %d follows %d accounts, want %d", user, count, opts.follows)
		}
	}
	for _, edge := range edgesA {
		if edge.follower == edge.followee || edge.follower < 0 || edge.follower >= opts.users || edge.followee < 0 || edge.followee >= opts.users {
			t.Fatalf("invalid local follow edge: %+v", edge)
		}
	}
}

func TestSyntheticNotesAreOrderedAndSemanticallyPopulated(t *testing.T) {
	opts := options{users: 2, notesPerUser: 100, storageDir: "/devlab/storage"}
	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	ids, _ := accountIDs(opts, base)
	notesA, visibilityA := buildNotes(opts, base, ids, aidxAt(base, "file", 1))
	notesB, visibilityB := buildNotes(opts, base, ids, aidxAt(base, "file", 1))
	if len(notesA) != 200 || !reflect.DeepEqual(notesA, notesB) || !reflect.DeepEqual(visibilityA, visibilityB) {
		t.Fatal("note output is not deterministic or has the wrong size")
	}
	seen := make(map[string]bool, len(notesA))
	for i, n := range notesA {
		if n.files == nil || n.visible == nil {
			t.Fatalf("note arrays must be empty arrays rather than NULL: %+v", n)
		}
		if seen[n.id] {
			t.Fatalf("duplicate note ID %q", n.id)
		}
		seen[n.id] = true
		if i > 0 && notesA[i-1].id >= n.id {
			t.Fatalf("note IDs are not in increasing time order: %q then %q", notesA[i-1].id, n.id)
		}
		if n.visibility == "specified" && (len(n.visible) != 1 || n.visible[0] == ids[n.author]) {
			t.Fatalf("specified note has no distinct local recipient: %+v", n)
		}
		if n.visibility != "specified" && len(n.visible) != 0 {
			t.Fatalf("non-specified note carries recipients: %+v", n)
		}
		if i%100%10 == 0 && len(n.files) != 1 {
			t.Fatalf("attachment slot %d has no file reference", i)
		}
	}
	if visibilityA["public"] != 192 || visibilityA["home"] != 2 || visibilityA["followers"] != 4 || visibilityA["specified"] != 2 {
		t.Fatalf("unexpected visibility distribution: %#v", visibilityA)
	}
}
