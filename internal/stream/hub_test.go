/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package stream

import (
	"context"
	"sync"
	"testing"
	"time"
)

// stalledBridge is a bridge whose publication waits until it is released,
// which is the Redis of the stream when it stops answering.
type stalledBridge struct {
	// started is closed when the writer of the hub is inside the bridge, and
	// it is how a test knows that the writer is stalled rather than merely
	// slow.
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func newStalledBridge() *stalledBridge {
	return &stalledBridge{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
}

func (b *stalledBridge) publish(ctx context.Context, event Event) (int64, error) {
	b.once.Do(func() { close(b.started) })
	<-b.release
	// The number of the instance is not given, which is the answer of a
	// Redis that cannot be reached: the hub falls back to the number of the
	// process.
	return 0, context.DeadlineExceeded
}

func (b *stalledBridge) subscribe(ctx context.Context, deliver func(Event)) error { return nil }

func (b *stalledBridge) replay(ctx context.Context, since int64) ([]Event, bool, error) {
	return nil, false, nil
}

func (b *stalledBridge) close() error { return nil }

// TestPublishReturnsWhenTheWriterIsStalled holds the hub to the bound of the
// wait of a caller.
//
// The writer of the hub spends a round trip to the Redis on every event, so a
// Redis that stopped answering makes the queue of the writer full and leaves
// every caller of Publish waiting. Without the bound the wait has no end and
// the stall of the Redis becomes the stall of every write of the instance.
func TestPublishReturnsWhenTheWriterIsStalled(t *testing.T) {
	bridge := newStalledBridge()
	hub := NewHub()
	hub.bridge = bridge

	// The first event takes the writer into the bridge, which leaves the
	// queue of the writer empty.
	hub.Publish(Event{Type: string(DeliveryNotes)})
	<-bridge.started

	// The queue takes the events of the buffer, and the caller beyond it is
	// the one that has to be let go.
	for i := 0; i < publishBuffer; i++ {
		hub.Publish(Event{Type: string(DeliveryNotes)})
	}

	start := time.Now()
	hub.Publish(Event{Type: string(DeliveryNotes)})
	elapsed := time.Since(start)

	if elapsed < publishTimeout {
		t.Fatalf("Publish returned after %s, want it to wait for the queue for %s", elapsed, publishTimeout)
	}
	if elapsed > 10*publishTimeout {
		t.Fatalf("Publish waited %s for a queue that is full, want at most %s", elapsed, publishTimeout)
	}

	// The bridge is let go, and the writer takes every event that the queue
	// took. The event that was dropped was never numbered, so the number of
	// the hub stops at the number of the events that were written.
	close(bridge.release)

	want := int64(publishBuffer + 1)
	deadline := time.Now().Add(10 * time.Second)
	for hub.Sequence() < want && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := hub.Sequence(); got != want {
		t.Fatalf("the hub numbered %d events, want %d: the event that was dropped must not take a number", got, want)
	}
}

// TestPublishDeliversEveryEventOfAHealthyHub holds the hub to the delivery of
// the events that it took.
//
// The bound of the wait must not drop the events of a writer that keeps the
// pace: a burst that fits in the queue of the writer is delivered whole, and
// the numbers of the events are the order of the calls.
func TestPublishDeliversEveryEventOfAHealthyHub(t *testing.T) {
	hub := NewHub()
	sub := hub.Subscribe()
	defer sub.Close()

	const events = 100
	for i := 0; i < events; i++ {
		hub.Publish(Event{Type: string(DeliveryNotes), Body: map[string]any{"i": i}})
	}

	for want := int64(1); want <= events; want++ {
		select {
		case event, ok := <-sub.Events():
			if !ok {
				t.Fatalf("the subscription ended after %d events", want-1)
			}
			if event.Seq != want {
				t.Fatalf("the event %d carries the number %d, want %d", want-1, event.Seq, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("the event %d of %d never arrived", want, events)
		}
	}
}
