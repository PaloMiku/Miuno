/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package stream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/PaloMiku/miuno/internal/config"
)

// The names of the keys of the Redis of the stream.
//
// The upstream backend publishes the events of the instance on the channels of
// Redis, and the names of them are the names of the channels
// (packages/backend/src/server/api/stream/index.ts). This port keeps the
// events in a Redis of its own, because the events of this port carry a
// sequence number that the events of the upstream backend do not carry, and
// because the events of the upstream backend are read by the clients of the
// upstream backend, which know nothing of the sequence number.
const (
	// broadcastChannel is the channel that the events of the instance are
	// published on.
	//
	// Every node of the instance subscribes to it, so the events that one
	// node publishes reach the clients of the others. This is the part that
	// makes the instance scale sideways: the hub of the port used to keep
	// the events in the process, and a client that was served by another
	// node heard of nothing that the first node published.
	broadcastChannel = "stream:broadcast"

	// replayStream is the stream that the events of the instance are kept
	// in, for a while.
	//
	// The stream is a log with a number in the name of every entry, and the
	// number is the sequence number of the event. A client that comes back
	// after a while asks for the events that came after the one it knows,
	// and the entries of the stream between the two are exactly those
	// events.
	replayStream = "stream:replay"

	// replaySequenceKey is the key of the number of the last event of the
	// instance.
	//
	// The number is a counter of the Redis, so that the nodes of the
	// instance number their events in one order. A client that moves from
	// one node to another may ask for the events it missed on the other
	// one, and the numbers of the two nodes are the numbers of the
	// instance.
	replaySequenceKey = "stream:sequence"
)

// The size of the window of the replay.
//
// The window is the time that an event is kept for, and it is the answer to
// the question of how long a client may be away and still be told what it
// missed. Two minutes is the window of the plan of the hardening of the
// architecture
// (../docs/plan/04-architecture-hardening.md, stage B3), and it is long
// enough for a client that closed its laptop and short enough for the
// entries of the stream to be a small number.
const replayWindow = 2 * time.Minute

// The size of the log of the replay.
//
// The log is trimmed to the size as well as to the age, because a busy
// instance writes more entries in two minutes than a quiet one and the age
// alone would let the log grow without a bound.
const replayLength = 10000

// redisTimeout bounds the question of the Redis of the stream.
//
// The stream is the way the instance tells its nodes about the events, and a
// question of it that takes a long time is a question that holds the
// publication of the events.
const redisTimeout = 2 * time.Second

// ErrNoRedis is returned when the instance names no Redis for the stream.
var ErrNoRedis = errors.New("stream: the instance names no redis for the stream")

// bridge is the part of a hub that reaches the other nodes of the instance.
//
// It is an interface rather than a structure so that the hub of the process
// and the hub of the Redis are the same hub with a different bridge, and so
// that a test may give the hub a bridge of its own.
type bridge interface {
	// publish writes an event to the other nodes of the instance.
	//
	// It answers with the sequence number that the event was given, and
	// the number is the number of the instance rather than the number of
	// the process that published it.
	publish(ctx context.Context, event Event) (int64, error)

	// subscribe reads the events of the other nodes of the instance and
	// hands them to the given function until the context is done.
	subscribe(ctx context.Context, deliver func(Event)) error

	// replay reads the events that came after the given sequence number.
	//
	// The answer is empty when the events are not kept any more, and the
	// second answer says whether the window of the log begins after the
	// event the client knows. A gap is a client that missed events that the
	// instance cannot give it: the client has to ask the instance for the
	// state rather than for the events.
	replay(ctx context.Context, since int64) ([]Event, bool, error)

	// close ends the bridge.
	close() error
}

// NewRedisClient returns a client of the Redis of the instance.
//
// The Redis of the stream is the Redis of the queues of the instance, the way
// the upstream backend publishes its events on the Redis of the queues
// (packages/backend/src/server/api/stream/index.ts).
//
// A configuration that names no Redis gives no client, and the caller then
// keeps the events of the stream in the process.
func NewRedisClient(cfg *config.Config) redis.UniversalClient {
	if cfg == nil {
		return nil
	}

	options := cfg.JobQueueRedis()
	if options.Host == "" {
		return nil
	}

	return redis.NewClient(&redis.Options{
		Addr:     options.Addr(),
		Password: options.Password,
		DB:       options.DB,
	})
}

// NewRedisHub returns a hub that keeps its events in the given Redis.
//
// The hub that is given is the hub of the instance, and it is the one the
// domains publish to: the bridge is set on it and the same hub is returned.
// A hub of its own would leave the events of the domains in the process, and
// the hub of the instance would carry none of them to the other nodes.
//
// A nil client gives a hub that keeps its events in the process, which is the
// hub that the instance of one node has always used.
//
// The bridge is not started here: the caller starts it with `ListenRemote`,
// because the reading of the events of the other nodes is a goroutine that
// lasts as long as the instance does.
//
// Source: the plan of the hardening of the architecture, stages B2, B3 and
// P1-1 (../docs/plan/04-architecture-hardening.md).
func NewRedisHub(client redis.UniversalClient, hub *Hub) *Hub {
	if hub == nil {
		hub = NewHub()
	}
	if client == nil {
		return hub
	}

	hub.bridge = &redisBridge{client: client}
	return hub
}

// redisBridge is the bridge of a hub that keeps its events in Redis.
type redisBridge struct {
	client redis.UniversalClient

	// prefix is the prefix of the keys of the bridge.
	//
	// It is empty for the bridge of the instance, and the name of the keys
	// of the instance is the name of the stream. A test gives it a prefix
	// of its own, so that it does not touch the events of the instance that
	// runs on the machine.
	prefix string
}

// key answers with the name of a key of the bridge.
func (b *redisBridge) key(name string) string {
	return b.prefix + name
}

// publish writes an event to the channel of the other nodes.
//
// The number of the event is given by the counter of the Redis, so that the
// nodes of the instance number their events in one order and a client that
// moves from one node to another may ask for the events it missed on the
// other one.
//
// The number is given before the event is written, because the number is
// part of the event: the entry of the stream of the replay carries it, and
// an entry that carries the number of zero is an entry that a client may
// not be told about.
//
// The number and the writing of the event are one script, so that the number
// of an event and the event itself are not separated by the crash of the
// node that wrote them. The script also writes the event to the stream of
// the replay, so that the event that the other nodes hear of at once is the
// event that a client that comes back may be told about.
//
// A Redis that cannot be reached is answered with an error, and the caller
// falls back to the number of the process: an event that is delivered to the
// clients of this node with the number of the process is better than an event
// that is not delivered at all.
func (b *redisBridge) publish(ctx context.Context, event Event) (int64, error) {
	bodyJSON, typeJSON, err := marshalParts(event)
	if err != nil {
		return 0, err
	}

	// The name of the node is written into the entry as the text of a JSON
	// string, the way the name of the event is, because the script
	// assembles the entry out of the parts.
	originJSON, err := json.Marshal(event.Origin)
	if err != nil {
		return 0, fmt.Errorf("stream: write the origin of the event: %w", err)
	}

	// The script gives the event its number and writes it, so that the
	// number of an event and the event itself are never separated by the
	// crash of the node that wrote them.
	//
	// The last argument is the identifier of the oldest entry that the log
	// still holds, which is the moment of the window: the log is trimmed by
	// the age as well as by the length, because a quiet instance would
	// otherwise keep the entries of the size alone, which may be days old.
	window := strconv.FormatInt(time.Now().Add(-replayWindow).UnixMilli(), 10) + "-0"
	number, err := publishScript.Run(ctx, b.client,
		[]string{b.key(replaySequenceKey), b.key(replayStream)},
		bodyJSON, typeJSON, int64(replayLength), string(originJSON), window).Int64()
	if err != nil {
		return 0, fmt.Errorf("stream: publish the event: %w", err)
	}

	// The text of the event is written again here for the channel, with the
	// number that the script gave it. The two texts are the same: the
	// script builds it out of the same two parts.
	event.Seq = number
	raw, err := MarshalEvent(event)
	if err != nil {
		// The event is already written to the stream of the replay, and
		// the channel is a best effort: a client that comes back is told
		// about the event by the stream, and the other nodes hear of it
		// by the channel when the channel takes it.
		return number, nil
	}

	_ = b.client.Publish(ctx, b.key(broadcastChannel), raw).Err()

	return number, nil
}

// subscribe reads the events of the other nodes until the context is done.
func (b *redisBridge) subscribe(ctx context.Context, deliver func(Event)) error {
	sub := b.client.Subscribe(ctx, b.key(broadcastChannel))
	defer func() { _ = sub.Close() }()

	// The subscription is waited for before the reading starts, because a
	// read that begins before the subscription is ready misses the events
	// that are published in between.
	if _, err := sub.Receive(ctx); err != nil {
		return fmt.Errorf("stream: subscribe to the events of the instance: %w", err)
	}

	ch := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return nil
		case message, ok := <-ch:
			if !ok {
				return nil
			}

			event, err := UnmarshalEvent([]byte(message.Payload))
			if err != nil {
				// An event that cannot be read is an event of a kind
				// that this node does not know, and it is dropped
				// rather than stopping the reading of the others.
				continue
			}
			deliver(event)
		}
	}
}

// replay reads the events that came after the given sequence number.
//
// The entries of the stream carry the number of their event, so the entries
// that are wanted are the ones whose number is above the number of the
// client. The whole window is read and the entries are filtered here,
// because the number of an entry is the number of the moment it was written
// and not the number of the event.
func (b *redisBridge) replay(ctx context.Context, since int64) ([]Event, bool, error) {
	entries, err := b.client.XRevRangeN(ctx, b.key(replayStream), "+", "-", int64(replayLength)).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("stream: read the events of the replay: %w", err)
	}

	// The number of the last event of the instance tells whether the client
	// missed events that the log no longer holds. The log is read from the
	// newest entry, so the oldest entry of the window is the one that tells
	// where the window begins.
	last, err := b.client.Get(ctx, b.key(replaySequenceKey)).Int64()
	if err != nil && !errors.Is(err, redis.Nil) {
		return nil, false, fmt.Errorf("stream: read the number of the last event: %w", err)
	}

	// The entries come back in the reverse order of their numbers, and the
	// client wants them in the order they were made.
	var events []Event
	next := int64(0)
	for i := len(entries) - 1; i >= 0; i-- {
		raw, ok := entries[i].Values["event"].(string)
		if !ok {
			continue
		}

		event, err := UnmarshalEvent([]byte(raw))
		if err != nil {
			continue
		}
		if event.Seq <= since {
			continue
		}
		// The entries are read from the oldest one, so the first event
		// above the event of the client is the one that tells where the
		// window of the client begins.
		if next == 0 {
			next = event.Seq
		}
		events = append(events, event)
	}

	// A client that knows no event asks for nothing, and its number is not
	// a position in the log.
	if since <= 0 {
		return events, false, nil
	}

	// The window begins after the event the client knows, and the events in
	// between are gone: the log was trimmed by its size or by its age. The
	// second case is a log that holds no entry at all while the instance
	// published events after the client left.
	if next == 0 {
		return events, last > since, nil
	}
	if next > since+1 {
		// The numbers of the events of the instance are contiguous, so a
		// window that begins after the next number means that the events
		// in between were trimmed. A number that was given to an event
		// that never reached the log makes the same gap, and the client
		// has to resynchronize for it as well.
		return events, true, nil
	}

	return events, false, nil
}

// close ends the bridge.
func (b *redisBridge) close() error { return nil }

// publishScript gives an event its number and writes it to the stream of the
// replay.
//
// The number and the write are one command, so that the number of an event
// and the event itself are never separated by the crash of the node that
// wrote them: an event with a number and without a body in the stream of the
// replay is an event that a client may be told about and that nobody may
// replay.
var publishScript = redis.NewScript(`
local number = redis.call('INCR', KEYS[1])
local event = '{"type":' .. ARGV[2] .. ',"seq":' .. number .. ',"origin":' .. ARGV[4] .. ',"body":' .. ARGV[1] .. '}'
redis.call('XADD', KEYS[2], 'MAXLEN', '~', ARGV[3], '*', 'event', event)
redis.call('XTRIM', KEYS[2], 'MINID', ARGV[5])
return number
`)
