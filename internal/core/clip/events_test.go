/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package clip

import (
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/stream"
)

// aShortWindow shortens the window of the changes of a clip to the given time
// and puts it back when the test ends.
func aShortWindow(t *testing.T, window time.Duration) {
	t.Helper()

	previous := clipUpdateWindow
	clipUpdateWindow = window
	t.Cleanup(func() { clipUpdateWindow = previous })
}

// theClipEvents returns the subscription of the changes of the clips.
func theClipEvents(t *testing.T) *stream.Subscriber {
	t.Helper()

	subscriber := stream.Default.Subscribe()
	t.Cleanup(subscriber.Close)
	return subscriber
}

// aChangeOfTheClip reads the next change of the given clip, and reports
// whether one arrived before the deadline.
//
// The changes of the other clips are passed over: the stream is the stream of
// the instance, and the test listens to it beside whatever else publishes to
// it.
func aChangeOfTheClip(subscriber *stream.Subscriber, clipID string, wait time.Duration) (string, bool) {
	deadline := time.NewTimer(wait)
	defer deadline.Stop()

	for {
		select {
		case event, ok := <-subscriber.Events():
			if !ok {
				return "", false
			}
			if event.Type != string(stream.DeliveryClip) {
				continue
			}
			change, ok := event.Body.(stream.ClipStreamEvent)
			if !ok || change.ClipID != clipID {
				continue
			}
			return change.Type, true
		case <-deadline.C:
			return "", false
		}
	}
}

// TestABurstOfChangesIsToldTwice holds the gathering of the changes of a clip.
//
// The rules are the ones of the upstream ClipService: the first change of a
// burst is told at once, the changes inside the window of it are not told, and
// the end of the window tells that the clip changed again. A clip that is
// filled with twenty notes is a reload of the clients that watch it twice
// rather than twenty times.
func TestABurstOfChangesIsToldTwice(t *testing.T) {
	aShortWindow(t, 150*time.Millisecond)
	events := theClipEvents(t)

	service := NewService(nil, nil, nil)

	// The first change of the burst is told at once.
	service.publishUpdated("the-clip")
	if kind, ok := aChangeOfTheClip(events, "the-clip", time.Second); !ok || kind != stream.EventClipUpdated {
		t.Fatalf("the first change of the clip answered with %q, want %q", kind, stream.EventClipUpdated)
	}

	// The changes inside the window wait for the end of it.
	service.publishUpdated("the-clip")
	service.publishUpdated("the-clip")
	if kind, ok := aChangeOfTheClip(events, "the-clip", clipUpdateWindow/2); ok {
		t.Fatalf("a change inside the window was told as %q", kind)
	}

	// The end of the window tells that the clip changed, once.
	if kind, ok := aChangeOfTheClip(events, "the-clip", 2*time.Second); !ok || kind != stream.EventClipUpdated {
		t.Fatalf("the end of the window answered with %q, want %q", kind, stream.EventClipUpdated)
	}

	// Nothing is left to say: the window is closed and the burst ended.
	if kind, ok := aChangeOfTheClip(events, "the-clip", clipUpdateWindow*2); ok {
		t.Fatalf("the clip answered with a change of %q that no burst made", kind)
	}

	// A change after the window is the first change of a new burst, so it is
	// told at once.
	service.publishUpdated("the-clip")
	if kind, ok := aChangeOfTheClip(events, "the-clip", time.Second); !ok || kind != stream.EventClipUpdated {
		t.Fatalf("the change after the window answered with %q, want %q", kind, stream.EventClipUpdated)
	}
}

// TestTheDeletionOfAClipDropsItsWindow holds what a deleted clip announces.
//
// A clip that is gone is told by its deletion, and the change that waited for
// the window of it is a clip that is not there any more: the window is dropped
// rather than told after the deletion.
func TestTheDeletionOfAClipDropsItsWindow(t *testing.T) {
	aShortWindow(t, 150*time.Millisecond)
	events := theClipEvents(t)

	service := NewService(nil, nil, nil)

	service.publishUpdated("the-clip")
	if _, ok := aChangeOfTheClip(events, "the-clip", time.Second); !ok {
		t.Fatal("the first change of the clip was not told")
	}

	// The deletion of the clip comes inside the window of a change, and the
	// change is dropped with the window: the service drops the window first
	// and tells the deletion after it, the way the deletion writes the clip
	// away before it tells of it.
	service.publishUpdated("the-clip")
	service.cancelUpdated("the-clip")
	publishClip("the-clip", stream.EventClipDeleted)

	if kind, ok := aChangeOfTheClip(events, "the-clip", time.Second); !ok || kind != stream.EventClipDeleted {
		t.Fatalf("the deletion of the clip answered with %q, want %q", kind, stream.EventClipDeleted)
	}

	if kind, ok := aChangeOfTheClip(events, "the-clip", clipUpdateWindow*2); ok {
		t.Fatalf("the deleted clip answered with the change %q of a window it dropped", kind)
	}
}
