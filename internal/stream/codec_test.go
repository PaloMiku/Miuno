/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package stream

import "testing"

// TestEveryDeliveryCrossesANode holds the table of the bodies to the
// deliveries of the dispatcher.
//
// An event reaches the other nodes of the instance as the text of JSON, and it
// is read back as the structure that its delivery names. A delivery without an
// entry is an event that one node delivers and another one refuses, which is a
// client on the second node that waits for an event that never comes.
func TestEveryDeliveryCrossesANode(t *testing.T) {
	for _, delivery := range deliveries {
		if _, ok := bodyTypes[string(delivery)]; !ok {
			t.Errorf("the delivery %s names no body, so its events do not cross a node", delivery)
		}
	}

	for name := range bodyTypes {
		if !KnownDelivery(name) {
			t.Errorf("the body %s belongs to no delivery, so nothing reads it", name)
		}
	}
}

// TestAClipCrossesANode holds the event of a clip to the round trip of a node.
//
// The body of the event is a structure rather than a map, so it comes back as
// the value that the domains of the instance read with a type assertion: the
// pointer that the reading makes is not what the delivery looks for.
func TestAClipCrossesANode(t *testing.T) {
	made := Event{
		Type:   string(DeliveryClip),
		Seq:    42,
		Origin: "the-node",
		Body:   ClipStreamEvent{ClipID: "the-clip", Type: EventClipUpdated},
	}

	raw, err := MarshalEvent(made)
	if err != nil {
		t.Fatalf("write the event of the clip: %v", err)
	}

	back, err := UnmarshalEvent(raw)
	if err != nil {
		t.Fatalf("read the event of the clip: %v", err)
	}

	if back.Type != made.Type || back.Seq != made.Seq || back.Origin != made.Origin {
		t.Fatalf("the event came back as %+v, want %+v", back, made)
	}

	change, ok := back.Body.(ClipStreamEvent)
	if !ok {
		t.Fatalf("the body of the event came back as %T, want the value of the structure", back.Body)
	}
	if change != made.Body.(ClipStreamEvent) {
		t.Fatalf("the change of the clip came back as %+v, want %+v", change, made.Body)
	}
}
