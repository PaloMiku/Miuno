/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package stream

import (
	"encoding/json"
	"fmt"
)

// bodyTypes is the table of the structures of the bodies of the events.
//
// The name of the event is the name of the channel, and the table is the
// table of the channels of the upstream backend.
//
// The functions answer with an empty structure, and the value of it is what
// the event carries: the domains of the instance read the body of an event
// with a type assertion to the value of the structure, and a pointer would
// not be found by it.
//
// The body of the timeline of the notes is the note itself, packed for the
// client, and it is a map rather than a structure.
//
// Source: packages/backend/src/server/api/stream/index.ts and the channels
// of packages/backend/src/server/api/stream/channels
var bodyTypes = map[string]func() any{
	"notesStream":        func() any { return &map[string]any{} },
	"noteStream":         func() any { return &NoteStreamEvent{} },
	"mainStream":         func() any { return &MainStreamEvent{} },
	"driveStream":        func() any { return &DriveStreamEvent{} },
	"clipStream":         func() any { return &ClipStreamEvent{} },
	"reversiStream":      func() any { return &ReversiStreamEvent{} },
	"reversiGameStream":  func() any { return &ReversiGameStreamEvent{} },
	"chatUserStream":     func() any { return &ChatUserStreamEvent{} },
	"chatRoomStream":     func() any { return &ChatRoomStreamEvent{} },
	"roleTimelineStream": func() any { return &RoleTimelineStreamEvent{} },
	"serverStats":        func() any { return &StatsEvent{} },
	"queueStats":         func() any { return &StatsEvent{} },
	"broadcastStream":    func() any { return &BroadcastStreamEvent{} },
	"adminStream":        func() any { return &AdminStreamEvent{} },
	"internalEvent":      func() any { return &InternalEvent{} },
}

// wireEvent is the text of an event that crosses a node.
//
// The name of the field of the body is the name of the channel, and the
// sequence number of the event is written with it, so that a node that reads
// the event back knows which number it has and which number the next one
// will have.
type wireEvent struct {
	Type string `json:"type"`
	Seq  int64  `json:"seq"`
	// Origin is the node that published the event.
	//
	// The node that reads the event back drops the events of its own, which
	// are the events that it has already delivered to its clients. An empty
	// origin is the event of a node of an older build, and the node falls
	// back to the sequence number for it.
	Origin string          `json:"origin"`
	Body   json.RawMessage `json:"body"`
}

// marshalParts writes the two parts of an event that the script of the
// publication assembles.
//
// The parts are the body of the event and the name of it, and the name is
// written as the text of a JSON string rather than as the text of a name, so
// that the script may put it into the event without thinking about it.
//
// The parts are written apart because the number of the event is given by the
// script of the publication, and the script has to put the number into the
// text of the event itself: an entry of the stream of the replay that carries
// the number of zero is an entry that a client may not be told about.
func marshalParts(event Event) (body string, typeName string, err error) {
	bodyRaw, err := json.Marshal(event.Body)
	if err != nil {
		return "", "", fmt.Errorf("stream: write the body of the event %q: %w", event.Type, err)
	}

	typeRaw, err := json.Marshal(event.Type)
	if err != nil {
		return "", "", fmt.Errorf("stream: write the name of the event %q: %w", event.Type, err)
	}

	return string(bodyRaw), string(typeRaw), nil
}

// MarshalEvent writes an event as the text that crosses a node.
//
// The body of the event is written with the structure it has, and the name of
// the event is the name of the channel, so that the event that is read back
// is the event that was written.
//
// An event whose body is a structure that the table above does not name is an
// event that cannot cross a node, and the write fails rather than writing
// something that the other node cannot read.
func MarshalEvent(event Event) ([]byte, error) {
	body, err := json.Marshal(event.Body)
	if err != nil {
		return nil, fmt.Errorf("stream: write the body of the event %q: %w", event.Type, err)
	}

	return json.Marshal(wireEvent{Type: event.Type, Seq: event.Seq, Origin: event.Origin, Body: body})
}

// UnmarshalEvent reads an event that crossed a node.
//
// The body of the event is read back as the structure that the name of the
// event names, so that the domains of the instance find the event the way
// they made it.
//
// An event whose name is not in the table is an event of a kind that this
// port does not know, and it is refused rather than read as an event with no
// body: a domain that is handed the wrong structure writes nonsense with it.
func UnmarshalEvent(raw []byte) (Event, error) {
	var wire wireEvent
	if err := json.Unmarshal(raw, &wire); err != nil {
		return Event{}, fmt.Errorf("stream: read the event: %w", err)
	}

	newBody, known := bodyTypes[wire.Type]
	if !known {
		return Event{}, fmt.Errorf("stream: the event %q is not an event of this port", wire.Type)
	}

	pointer := newBody()
	if len(wire.Body) > 0 {
		if err := json.Unmarshal(wire.Body, pointer); err != nil {
			return Event{}, fmt.Errorf("stream: read the body of the event %q: %w", wire.Type, err)
		}
	}

	// The body of the event is the value of the structure and not the
	// pointer to it: the domains of the instance read it with a type
	// assertion to the value, and a pointer would not be found by it.
	body, ok := deref(pointer)
	if !ok {
		return Event{}, fmt.Errorf("stream: the body of the event %q is not a body of this port", wire.Type)
	}

	return Event{Type: wire.Type, Seq: wire.Seq, Origin: wire.Origin, Body: body}, nil
}

// deref answers with the value that the pointer points at.
//
// The body of the timeline of the notes is a map and the map is a reference
// already, so it is answered as it is. The other bodies are structures, and
// the value of the structure is what the domains of the instance read.
func deref(pointer any) (any, bool) {
	switch typed := pointer.(type) {
	case *map[string]any:
		return *typed, true
	case *NoteStreamEvent:
		return *typed, true
	case *MainStreamEvent:
		return *typed, true
	case *DriveStreamEvent:
		return *typed, true
	case *ClipStreamEvent:
		return *typed, true
	case *RoleTimelineStreamEvent:
		return *typed, true
	case *StatsEvent:
		return *typed, true
	case *BroadcastStreamEvent:
		return *typed, true
	case *AdminStreamEvent:
		return *typed, true
	case *InternalEvent:
		return *typed, true
	}
	return nil, false
}
