/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package streaming

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/antenna"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/stream"
)

// TestTheStreamServesEveryUpstreamChannel holds the channel table to the
// nineteen names of the upstream backend.
func TestTheStreamServesEveryUpstreamChannel(t *testing.T) {
	want := []string{
		"admin",
		"antenna",
		"channel",
		"chatRoom",
		"chatUser",
		"clip",
		"drive",
		"globalTimeline",
		"hashtag",
		"homeTimeline",
		"hybridTimeline",
		"localTimeline",
		"main",
		"queueStats",
		"reversi",
		"reversiGame",
		"roleTimeline",
		"serverStats",
		"userList",
	}

	if got := ChannelNames(); !reflect.DeepEqual(got, want) {
		t.Errorf("the channels of the stream are %v, want %v", got, want)
	}
}

// TestTheChannelOfAnAntennaNeedsAnAntenna holds the subscription of an antenna
// to the antenna it names.
//
// A request that names no antenna leaves the connection without a channel
// rather than opening one that receives nothing.
func TestTheChannelOfAnAntennaNeedsAnAntenna(t *testing.T) {
	c := &connection{
		server:   &Server{deps: &api.Deps{}},
		user:     &sqlc.User{ID: "the-owner"},
		out:      make(chan frame, 8),
		channels: map[string]*clientChannel{},
	}

	body := json.RawMessage(`{"id":"the-channel","channel":"antenna","params":{}}`)
	if err := c.connect(context.Background(), body); err != nil {
		t.Fatalf("open the channel of an antenna without an antenna: %v", err)
	}

	if len(c.channels) != 0 {
		t.Fatalf("the channel of an antenna opened without an antenna: %v", c.channels)
	}
}

// TestTheChannelOfAnAntennaMatchesTheNotesOfTheAntenna holds the match of a
// note against the rules the subscription read.
//
// The rules of the antenna are applied beside the rules of every channel of
// the stream, so a note that the antenna watches is still a note the caller has
// to be allowed to see.
func TestTheChannelOfAnAntennaMatchesTheNotesOfTheAntenna(t *testing.T) {
	c := &connection{out: make(chan frame, 8), channels: map[string]*clientChannel{}}

	ch := &clientChannel{
		id:   "the-channel",
		name: "antenna",
		spec: channelSpecs["antenna"],
		params: channelParams{Antenna: &antenna.Rules{
			Src:      antenna.SrcAll,
			Keywords: [][]string{{"hello"}},
			Users:    map[string]bool{},
			Members:  map[string]bool{},
		}},
	}

	note := map[string]any{
		"userId":         "the-author",
		"visibility":     "public",
		"text":           "hello there",
		"fileIds":        []string{},
		"visibleUserIds": []string{},
		"user": map[string]any{
			"id":       "the-author",
			"username": "bob",
		},
	}

	if !acceptAntenna(c, ch, note) {
		t.Error("a note that holds the words of the antenna is not matched")
	}

	note["text"] = "goodbye"
	if acceptAntenna(c, ch, note) {
		t.Error("a note that holds none of the words of the antenna is matched")
	}

	// A note that only the accounts it names may see is not one of the notes
	// of the antenna of a visitor.
	note["text"] = "hello there"
	note["visibility"] = "specified"
	if acceptAntenna(c, ch, note) {
		t.Error("a note the caller may not see is matched")
	}

	// A channel whose rules were not read accepts nothing.
	empty := &clientChannel{id: "empty", name: "antenna", spec: channelSpecs["antenna"]}
	note["visibility"] = "public"
	if acceptAntenna(c, empty, note) {
		t.Error("a channel without the rules of an antenna matched a note")
	}
}

// TestTheChangeOfAClipReachesTheChannelsOfThatClip holds the delivery of a
// clip to the channels that watch it.
//
// A connection may watch several clips at once, and it may hold channels of
// other kinds beside them: the change of one clip is for the channel of that
// clip alone.
func TestTheChangeOfAClipReachesTheChannelsOfThatClip(t *testing.T) {
	c := &connection{
		out: make(chan frame, 8),
		channels: map[string]*clientChannel{
			"watched": {id: "watched", name: "clip", params: channelParams{ClipID: "the-clip"}},
			"other":   {id: "other", name: "clip", params: channelParams{ClipID: "another-clip"}},
			"drive":   {id: "drive", name: "drive"},
		},
	}

	if err := c.deliverClip(context.Background(), stream.Event{
		Body: stream.ClipStreamEvent{ClipID: "the-clip", Type: stream.EventClipUpdated},
	}); err != nil {
		t.Fatalf("deliver the change of the clip: %v", err)
	}

	var frames []frame
collecting:
	for {
		select {
		case f := <-c.out:
			frames = append(frames, f)
		default:
			break collecting
		}
	}

	if len(frames) != 1 {
		t.Fatalf("the change of one clip was written %d times, want once", len(frames))
	}

	message := frames[0].message
	if got := message["type"]; got != "channel" {
		t.Errorf("the frame is of type %v, want the envelope of a channel", got)
	}

	body, ok := message["body"].(map[string]any)
	if !ok {
		t.Fatalf("the frame carries no body: %v", message["body"])
	}
	if got := body["id"]; got != "watched" {
		t.Errorf("the frame names the channel %v, want the channel of the clip", got)
	}
	if got := body["type"]; got != stream.EventClipUpdated {
		t.Errorf("the frame tells the change %v, want %v", got, stream.EventClipUpdated)
	}

	// The upstream backend sends no payload with the change of a clip: a
	// client that hears of one asks the instance for the clip.
	if payload, ok := body["body"]; !ok || payload != nil {
		t.Errorf("the frame carries the payload %v, want none", payload)
	}
}

// TestTheChannelOfAClipNeedsAClip holds the subscription of a clip to the clip
// it names.
//
// A request that names no clip leaves the connection without a channel
// rather than opening one that receives nothing.
func TestTheChannelOfAClipNeedsAClip(t *testing.T) {
	c := &connection{
		server:   &Server{deps: &api.Deps{}},
		out:      make(chan frame, 8),
		channels: map[string]*clientChannel{},
	}

	body := json.RawMessage(`{"id":"the-channel","channel":"clip","params":{}}`)
	if err := c.connect(context.Background(), body); err != nil {
		t.Fatalf("open the channel of a clip without a clip: %v", err)
	}

	if len(c.channels) != 0 {
		t.Fatalf("the channel of a clip opened without a clip: %v", c.channels)
	}
}

// TestTheChannelOfAUserListNeedsAList holds the subscription of a list to the
// list it names.
//
// A request that names no list leaves the connection without a channel rather
// than opening one that receives nothing.
func TestTheChannelOfAUserListNeedsAList(t *testing.T) {
	c := &connection{
		server:   &Server{deps: &api.Deps{}},
		user:     &sqlc.User{ID: "the-owner"},
		out:      make(chan frame, 8),
		channels: map[string]*clientChannel{},
	}

	body := json.RawMessage(`{"id":"the-channel","channel":"userList","params":{}}`)
	if err := c.connect(context.Background(), body); err != nil {
		t.Fatalf("open the channel of a list without a list: %v", err)
	}

	if len(c.channels) != 0 {
		t.Fatalf("the channel of a list opened without a list: %v", c.channels)
	}
}

// TestTheChannelOfAUserListMatchesTheNotesOfTheList holds the match of a note
// against the memberships the subscription read.
func TestTheChannelOfAUserListMatchesTheNotesOfTheList(t *testing.T) {
	c := &connection{
		user:     &sqlc.User{ID: "the-owner"},
		out:      make(chan frame, 8),
		channels: map[string]*clientChannel{},
	}

	ch := &clientChannel{
		id:   "the-channel",
		name: "userList",
		spec: channelSpecs["userList"],
		params: channelParams{
			WithRenotes: true,
			UserList: map[string]bool{
				"the-author": false,
				"a-replier":  true,
			},
		},
	}

	note := map[string]any{
		"userId":         "the-author",
		"visibility":     "public",
		"fileIds":        []string{},
		"visibleUserIds": []string{},
	}

	if !acceptUserList(c, ch, note) {
		t.Error("a note of a member is not matched")
	}

	// A note of an account that is not a member is not one of the notes of
	// the list.
	note["userId"] = "a-stranger"
	if acceptUserList(c, ch, note) {
		t.Error("a note of an account outside the list is matched")
	}

	// A note of a channel is not one of the notes of a list timeline.
	note["userId"] = "the-author"
	note["channelId"] = "the-channel"
	if acceptUserList(c, ch, note) {
		t.Error("a note of a channel is matched")
	}
	delete(note, "channelId")

	// A pure renote is dropped when the channel does not keep them.
	note["renoteId"] = "the-renoted-note"
	ch.params.WithRenotes = false
	if acceptUserList(c, ch, note) {
		t.Error("a pure renote is matched when the channel does not keep them")
	}
	ch.params.WithRenotes = true
	delete(note, "renoteId")

	// A reply to an account the caller does not follow is dropped when the
	// member keeps its replies, unless it is a public reply.
	ch.params.UserList["the-author"] = true
	note["reply"] = map[string]any{"userId": "a-stranger", "visibility": "followers"}
	if acceptUserList(c, ch, note) {
		t.Error("a followers-only reply of a followed member is matched")
	}
	note["reply"].(map[string]any)["visibility"] = "public"
	if !acceptUserList(c, ch, note) {
		t.Error("a public reply of a followed member is not matched")
	}

	// A channel whose memberships were not read accepts nothing.
	empty := &clientChannel{id: "empty", name: "userList", spec: channelSpecs["userList"]}
	if acceptUserList(c, empty, note) {
		t.Error("a channel without memberships matched a note")
	}
}
