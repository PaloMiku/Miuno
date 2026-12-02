/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package stream delivers the events of the instance to the connections that
// listen for them.
//
// The upstream backend publishes the events through Redis, so that several
// instances share them. This port keeps them in the process, which holds as
// long as the instance runs.
package stream

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"sync"
	"time"

	"github.com/PaloMiku/miuno/internal/metrics"
)

// The size of the buffer of a subscriber.
//
// A subscriber that does not read its events fast enough misses them, the way
// a client that cannot keep up misses the events of the upstream backend.
const subscriberBuffer = 256

// Event is one event of the stream.
type Event struct {
	// Type is the name of the event, for example `notesStream`.
	Type string
	// Body is the payload of the event.
	Body any
	// Seq is the sequence number of the event.
	//
	// The number grows with every event that the hub publishes, and it is
	// the number that a client sends back when it connects, so that the
	// instance may replay the events that came after the one the client
	// knows. It is zero for an event that was made outside of the hub, which
	// is an event that no client may ask to be replayed.
	Seq int64
	// Origin is the node that published the event.
	//
	// A node of the instance reads the events of the other nodes back, and
	// its own events come back with them. The origin tells the two apart: an
	// event whose origin is the node itself is an echo that the node has
	// already delivered, and an event of another origin is an event that the
	// node has to deliver even when its number is below the number of an
	// event that the node published afterwards.
	//
	// It is empty for an event that was not published by a node of this
	// build, and such an event is deduplicated by its number.
	Origin string
	// BodyJSON is the body of the event as the text of JSON.
	//
	// It is written once, when the hub publishes the event, and it is the
	// text that the connections of the event write when they write it to
	// their clients. An instance of ten thousand connections writes the
	// frame of a popular note ten thousand times, and the writing of the
	// text of the note is the same work ten thousand times over.
	//
	// It is empty for an event whose body was changed for the client that
	// receives it, which is the event of a note that carries the reaction
	// of the caller: the reaction of one caller is not the reaction of
	// another, and the text of the note of the caller is written for him.
	BodyJSON []byte
}

// NoteStreamEvent is one change of a note.
//
// The upstream backend publishes the changes of a note on a channel of their
// own, which the connections that watch the note listen to.
type NoteStreamEvent struct {
	// ID is the identifier of the note.
	ID string
	// UserID is the author of the note.
	UserID string
	// Visibility tells who may see the note.
	Visibility string
	// VisibleUserIDs names the users that may see a note that is only for
	// the users it names.
	VisibleUserIDs []string
	// Type is the kind of the change, for example `reacted`.
	Type string
	// Body holds the details of the change.
	Body any
}

// MainStreamEvent is one event of the main channel.
//
// The upstream backend publishes the events of the main channel to the user
// they belong to, and the connections of that user hear of them.
type MainStreamEvent struct {
	// UserID is the identifier of the user the event belongs to.
	UserID string
	// Type is the name of the event, for example `follow`.
	Type string
	// Body is the payload of the event.
	Body any
}

// DriveStreamEvent is one change of the drive of an account.
//
// The upstream backend publishes the changes of the drive of an account on a
// channel of their own, which the connections of that account listen to.
type DriveStreamEvent struct {
	// UserID is the identifier of the account the event belongs to.
	UserID string
	// Type is the name of the event, for example `fileCreated`.
	Type string
	// Body is the payload of the event.
	Body any
}

// ClipStreamEvent is one change of a clip.
//
// The upstream backend publishes the changes of a clip on a channel of their
// own, which the connections that watch the clip listen to. The payload is
// nothing: a client that hears of a change asks the instance for the clip, so
// that the answer is the clip as the client may read it rather than the clip
// as the writer saw it.
type ClipStreamEvent struct {
	// ClipID is the identifier of the clip.
	ClipID string
	// Type is the kind of the change, `updated` or `deleted`.
	Type string
}

// ReversiStreamEvent is one event of the channel of reversi of an account.
//
// The upstream backend publishes the events of the account that plays on a
// channel of its own, which the connections of that account listen to.
type ReversiStreamEvent struct {
	// UserID is the identifier of the account the event belongs to.
	UserID string
	// Type is the name of the event, for example `matched`.
	Type string
	// Body is the payload of the event.
	Body any
}

// ReversiGameStreamEvent is one event of the channel of one game of reversi.
type ReversiGameStreamEvent struct {
	// GameID is the identifier of the game.
	GameID string
	// Type is the name of the event, for example `log`.
	Type string
	// Body is the payload of the event.
	Body any
}

// ChatUserStreamEvent is one event of a one-to-one conversation.
type ChatUserStreamEvent struct {
	// UserID is the account the connection belongs to.
	UserID string
	// OtherID is the account on the other side of the conversation.
	OtherID string
	// Type is the name of the event, for example `message`.
	Type string
	// Body is the payload of the event.
	Body any
}

// ChatRoomStreamEvent is one event of a chat room.
type ChatRoomStreamEvent struct {
	// RoomID is the identifier of the room.
	RoomID string
	// Type is the name of the event, for example `message`.
	Type string
	// Body is the payload of the event.
	Body any
}

// InternalEvent is one change of the instance that the connections react to.
//
// The upstream backend publishes them on a channel of their own, which the
// connections of the stream listen to, so that they can drop what they cached.
type InternalEvent struct {
	// Type is the name of the change, for example `follow`.
	Type string
	// FollowerID is the identifier of the user that follows.
	FollowerID string
	// FolloweeID is the identifier of the user that is followed.
	FolloweeID string
}

// RoleTimelineStreamEvent is one event of the channel of the timeline of a
// role.
//
// The upstream backend publishes the events of a role on a channel of their
// own, which the connections that watch the role listen to.
type RoleTimelineStreamEvent struct {
	// RoleID is the identifier of the role.
	RoleID string
	// Type is the name of the event, for example `note`.
	Type string
	// Body holds the details of the event.
	Body any
}

// StatsEvent is one measure of the instance.
//
// The upstream backend publishes the measures of the instance on a channel of
// their own, which the connections that watch them listen to.
type StatsEvent struct {
	// Type is the name of the measure, for example `serverStats`.
	Type string
	// Body holds the measure.
	Body any
}

// BroadcastStreamEvent is one event that every connection hears of.
//
// The upstream backend publishes them on a channel of their own, which every
// connection of the instance listens to.
type BroadcastStreamEvent struct {
	// Type is the name of the event, for example `emojiAdded`.
	Type string
	// Body is the payload of the event.
	Body any
}

// AdminStreamEvent is one event of the channel of the administrators.
//
// The upstream backend publishes the events of the administrators on a channel
// of their own, which the connections of the moderators listen to.
type AdminStreamEvent struct {
	// UserID is the identifier of the moderator the event belongs to.
	UserID string
	// Type is the name of the event, for example `newAbuseUserReport`.
	Type string
	// Body is the payload of the event.
	Body any
}

// Hub delivers the events to the subscribers.
//
// It is safe for concurrent use.
type Hub struct {
	mu          sync.RWMutex
	subscribers map[*Subscriber]struct{}

	// seq is the sequence number of the last event that the hub published.
	//
	// The number is a counter of the process, and it is the counter of the
	// instance when the instance runs alone. An instance that runs with
	// others takes the number of the Redis of the instance, so that the
	// numbers of the events of the instance are the numbers of the instance
	// and a client that moves from one node to another may ask for the
	// events that it missed on the other one.
	seq int64

	// bridge reaches the other nodes of the instance.
	//
	// It is nil for an instance that runs alone, and it is the bridge that
	// carries the events of the instance to the other nodes and the events
	// of the other nodes to this one.
	bridge bridge

	// nodeID is the name of this node in the events that it publishes.
	//
	// The events of the node come back through the subscription of the
	// other nodes, and the name is how the node tells its own events from
	// the events of the others.
	nodeID string

	// publishMu makes the publication of the events one at a time.
	//
	// The number of an event is given by the Redis, and the event is
	// delivered to the subscribers after the number. Two publications that
	// run at the same time may take their numbers in one order and write
	// them to the subscribers in the other one, and a client that keeps the
	// last number it saw would then skip an event when it comes back. The
	// lock holds the number and the delivery together, so that the numbers
	// of the events of this node are the order the subscribers hear them in.
	publishMu sync.Mutex

	// published carries the events from the callers to the single writer of
	// the hub, and writerOnce starts the writer.
	//
	// The upstream backend does not wait for the Redis when it publishes an
	// event, and the port did: every note, every reaction and every follow
	// waited for a round trip to the Redis before the call returned, and a
	// Redis that was slow was a silence of the whole instance. The writer is
	// the one goroutine that numbers and delivers the events, so the order
	// of the numbers is the order of the channel and a caller is not held by
	// the Redis.
	//
	// The queue is bounded: a writer that falls behind holds the callers
	// for a while rather than letting the memory of the instance grow
	// without a bound, and a caller that is held for publishTimeout drops
	// its event (the comment of Publish holds the reason).
	//
	// The queue is made with the hub, so that a publisher never reads it
	// before it is there. The once starts the writer, and nothing else.
	published  chan Event
	writerOnce sync.Once
}

// publishBuffer is the number of the events that wait for the writer.
//
// The writer spends one round trip to the Redis on every event, so a burst of
// a thousand events is the work of a second or two. The buffer holds the
// bursts and holds the callers beyond it, which is the back pressure that the
// queue of the connection has as well.
const publishBuffer = 1024

// publishTimeout is the longest time a caller waits for the writer.
//
// The wait only happens when the writer is a whole buffer behind, which is a
// writer that waits for a Redis that stopped answering. A wait without an end
// turns the stall of one dependency into the stall of every write of the
// instance: the note, the reaction and the follow all hand their event to the
// hub before they answer, so a caller that waits for the hub is a request that
// waits for the Redis. The event is dropped instead, and the measure of the
// drops is the way the operator sees it.
//
// The time is short for the reason the wait only begins behind a full buffer:
// a request of the API that waits for a dependency of the stream is a request
// that the connections of the instance hold.
const publishTimeout = 250 * time.Millisecond

// NewHub returns an empty hub.
func NewHub() *Hub {
	return &Hub{
		subscribers: map[*Subscriber]struct{}{},
		nodeID:      newNodeID(),
		published:   make(chan Event, publishBuffer),
	}
}

// newNodeID returns the name of a node.
//
// The name is random rather than the name of the machine or the number of the
// process, because two nodes of an instance may run on one machine and a name
// that the two of them share would make each of them drop the events of the
// other as its own.
func newNodeID() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		// A node without a name still works: its events are deduplicated
		// by their numbers, which is the rule of the events of an older
		// build as well.
		return ""
	}
	return hex.EncodeToString(buf[:])
}

// Subscribe returns a subscriber that receives the events of the hub.
func (h *Hub) Subscribe() *Subscriber {
	sub := &Subscriber{
		hub:    h,
		events: make(chan Event, subscriberBuffer),
	}

	h.mu.Lock()
	h.subscribers[sub] = struct{}{}
	h.mu.Unlock()

	return sub
}

// Publish hands an event to the writer of the hub.
//
// The call returns before the event is numbered and delivered: the upstream
// backend does not wait for the Redis either, and a caller that waits for it
// is a request that waits for the Redis. The writer takes the events in the
// order they were handed to it, so the numbers of the events of this node are
// the order the subscribers hear them in.
//
// The call waits when the queue of the writer is full, because an event that
// is dropped silently is a client that keeps a timeline with a hole in it.
//
// The wait is bounded by publishTimeout: a queue that is still full after it
// is a writer that waits for a Redis that stopped answering, and a caller that
// waits for the writer beyond that is a write of the instance that waits for
// the Redis. Such an event is dropped and counted rather than held, so that
// the stall of the stream costs the timeline of a client an event and not the
// instance its writes. The event is dropped before it is numbered, so the
// number of the event that a client keeps never skips the number of an event
// that was never written.
func (h *Hub) Publish(event Event) {
	h.writerOnce.Do(func() {
		go h.write()
	})

	timer := time.NewTimer(publishTimeout)
	defer timer.Stop()

	select {
	case h.published <- event:
	case <-timer.C:
		metrics.StreamPublishDropped()
	}
}

// write numbers and delivers the events until the process ends.
func (h *Hub) write() {
	for event := range h.published {
		h.publish(event)
	}
}

// publish numbers an event and delivers it to every subscriber.
//
// A subscriber whose buffer is full misses the event, because the port does
// not let a slow client hold up the others.
//
// The event carries the sequence number that the hub gave it, and the number
// grows with every event that the hub publishes.
func (h *Hub) publish(event Event) {
	// The number and the delivery of the event are one step, so that the
	// numbers of the events of this node are the order the subscribers hear
	// them in (the comment of publishMu holds the reason). The writer is one
	// goroutine, and the lock keeps the rule for a hub that ends with more
	// than one.
	h.publishMu.Lock()
	defer h.publishMu.Unlock()

	// The event carries the name of this node, so that the echo of it is
	// told apart from the events of the other nodes.
	event.Origin = h.nodeID

	// The number of the event is the number of the instance when the
	// instance has a bridge to the other nodes, and it is the number of the
	// process when it does not.
	//
	// The number of the instance is given by the bridge, because the bridge
	// is the Redis of the instance and the counter of it is the counter of
	// the whole of the instance.
	if h.bridge != nil {
		ctx, cancel := context.WithTimeout(context.Background(), redisTimeout)
		number, err := h.bridge.publish(ctx, event)
		cancel()

		if err == nil {
			event.Seq = number

			// The number of this node moves with the number of the
			// instance, because the event is about to be delivered
			// here and the echo of it will come back through the
			// subscription of the other nodes. Without the move the
			// echo is not recognized as the event that this node has
			// already delivered, and every event of the node is
			// delivered twice.
			h.mu.Lock()
			if number > h.seq {
				h.seq = number
			}
			h.mu.Unlock()
		} else {
			// A Redis that cannot be reached is not a reason to
			// deliver nothing: the event goes to the clients of this
			// node with the number of the process, and the number of
			// the instance will be above it when the Redis comes
			// back.
			h.mu.Lock()
			h.seq++
			event.Seq = h.seq
			h.mu.Unlock()
		}
	} else {
		h.mu.Lock()
		h.seq++
		event.Seq = h.seq
		h.mu.Unlock()
	}

	// The body of the event is written as the text of JSON once, here,
	// and the connections of the event write that text rather than
	// writing it again for every connection.
	//
	// The body of the timeline of the notes is the one that is written
	// the most: an instance of ten thousand connections writes the frame
	// of a popular note ten thousand times, and the writing of the text of
	// the note is the same work ten thousand times over.
	if packed, ok := event.Body.(map[string]any); ok {
		if raw, err := json.Marshal(packed); err == nil {
			event.BodyJSON = raw
		}
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	for sub := range h.subscribers {
		select {
		case sub.events <- event:
		default:
		}
	}
}

// ListenRemote starts the reading of the events of the other nodes.
//
// It is called once at the start up of the instance, and it reads until the
// context is done. The events of the other nodes are delivered to the
// subscribers of the hub the way the events of this node are.
//
// A hub that has no bridge answers without doing anything: an instance that
// runs alone has no other node to hear of.
//
// The name is not `Subscribe` because the hub already has a subscription of
// its own, which is the one that a connection of the stream holds.
func (h *Hub) ListenRemote(ctx context.Context) error {
	if h.bridge == nil {
		return nil
	}
	return h.bridge.subscribe(ctx, h.deliverRemote)
}

// deliverRemote delivers an event of another node to the subscribers of this
// node.
//
// An event whose origin is this node is the echo of an event that this node
// has already delivered, and it is dropped: a node that publishes and reads
// its own events would deliver every event of the instance twice.
//
// An event of an older build carries no origin, and it is dropped when its
// number is not above the number of the last one of this node, which is the
// rule that the port followed before the origin existed.
//
// An event of another node is delivered even when its number is below the
// number of an event that this node published in between. The two numbers were
// given by the Redis in one order, and the events reached the two nodes in
// another one: the number is the order of the log of the replay, and not the
// order in which the nodes happen to hear of the events. The number of the
// node moves with the largest one it has seen, so that the replay of a client
// that comes back starts after the last event of the instance.
func (h *Hub) deliverRemote(event Event) {
	if event.Origin != "" && event.Origin == h.nodeID {
		return
	}

	h.mu.Lock()
	if event.Origin == "" && event.Seq <= h.seq {
		h.mu.Unlock()
		return
	}
	if event.Seq > h.seq {
		h.seq = event.Seq
	}
	h.mu.Unlock()

	h.mu.RLock()
	defer h.mu.RUnlock()

	for sub := range h.subscribers {
		select {
		case sub.events <- event:
		default:
		}
	}
}

// Replay reads the events that came after the given sequence number.
//
// The answer is the events of the window of the replay, and it is empty when
// the events are not kept any more.
//
// The events are delivered to the given function in the order of their
// numbers, so that a client hears of them in the order they were made.
//
// The second answer says whether the client missed events that the window of
// the log does not hold any more. A client that is told of a gap has to ask
// the instance for the state rather than for the events.
//
// A hub that has no bridge answers without doing anything: an instance that
// runs alone keeps no events, so there is nothing to replay.
func (h *Hub) Replay(ctx context.Context, since int64, deliver func(Event)) (bool, error) {
	if h.bridge == nil {
		return false, nil
	}

	events, gap, err := h.bridge.replay(ctx, since)
	if err != nil {
		return false, err
	}

	for _, event := range events {
		deliver(event)
	}
	return gap, nil
}

// Sequence answers with the sequence number of the last event that the hub
// published.
//
// It is the number that a client sends back when it connects, and the number
// that the replay of the instance starts from.
func (h *Hub) Sequence() int64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.seq
}

// Subscribers answers with the number of the subscriptions of the hub.
//
// The number is read by the measures of the instance, and it is the number of
// the connections that the hub publishes to rather than the number of the
// channels that a connection listens for: the upstream backend sends every
// event of a channel to every connection of it, and a connection that listens
// for nothing is still a connection of the instance.
func (h *Hub) Subscribers() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.subscribers)
}

// remove ends the subscription of a subscriber.
func (h *Hub) remove(sub *Subscriber) {
	h.mu.Lock()
	delete(h.subscribers, sub)
	h.mu.Unlock()
}

// Subscriber receives the events of a hub.
type Subscriber struct {
	hub    *Hub
	events chan Event
	once   sync.Once
}

// Events returns the channel the events arrive in.
//
// The channel is closed when the subscription ends.
func (s *Subscriber) Events() <-chan Event {
	return s.events
}

// Close ends the subscription.
func (s *Subscriber) Close() {
	s.once.Do(func() {
		s.hub.remove(s)
		close(s.events)
	})
}

// Default is the process wide hub that the backend publishes to.
var Default = NewHub()
