/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package streaming

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/PaloMiku/miuno/internal/core/antenna"
	"github.com/PaloMiku/miuno/internal/core/auth"
	"github.com/PaloMiku/miuno/internal/core/clip"
	"github.com/PaloMiku/miuno/internal/core/reversi"
	"github.com/PaloMiku/miuno/internal/core/userlist"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/metrics"
	"github.com/PaloMiku/miuno/internal/stream"
)

// connection is one WebSocket connection of the stream.
type connection struct {
	server *Server
	conn   *websocket.Conn
	user   *sqlc.User
	token  *sqlc.AccessToken
	viewer *viewer

	// moderator tells whether the account of the connection holds the
	// moderator privilege.
	//
	// It is nil until a channel asks for it, and the read of it costs the
	// roles of the account.
	moderator *bool

	// channels holds the channels of the connection, by the identifier the
	// client gave them.
	channels map[string]*clientChannel
	// watched holds the notes the connection watches, and how often.
	watched map[string]int
	// order holds the watched notes in the order they were watched, so that
	// the oldest one may be dropped.
	order []string

	// out holds the frames that wait to be written.
	out chan frame

	// urgent holds the messages that must be written even when the queue of
	// the connection is full.
	//
	// The queue of the connection is full when the client does not read its
	// messages fast enough, and the message that tells the client that it
	// missed something is the one message that must get through: the
	// client that is told may ask the instance for what it missed, and the
	// client that is not told keeps a timeline with a hole in it and no
	// way of knowing that it has one.
	//
	// The channel holds one message at a time, and a message that is
	// already there is not replaced: the client is told once, and the
	// second time it would learn nothing new.
	urgent chan frame
	// latest holds the last message of every kind of event that is a state
	// rather than an occurrence.
	//
	// A state is the last value of something that the client reads, and a
	// client that is behind may be given the last one rather than all of
	// them: the statistics of the instance and the change of a note are
	// states, and a note that arrives is an occurrence.
	//
	// The map is keyed by the kind of the event, and the value is the
	// message itself. A message that replaces another one of the same kind
	// takes its place, and the one it replaces is never written.
	latest map[string]frame

	mu sync.Mutex
	// lastActive is the moment the client last sent a text message.
	//
	// The writes of the server are not recorded here: the connection is
	// heard from by the client, and a server that pokes a connection every
	// twenty seconds would keep a connection that nobody listens to.
	lastActive time.Time
	// pongAt is the moment of the last ping of the protocol that the peer
	// answered, as UnixNano.
	//
	// A pong is a control frame, so it never reaches the read loop that
	// records the text messages. The probe of the connection records it
	// instead, because a browser answers the ping of the protocol without
	// the code of the application: a tab whose timers are paused stays
	// alive, while its heartbeat of the stream is paused with it.
	pongAt atomic.Int64
	// probing tells that a ping of the protocol waits for the answer of the
	// peer.
	//
	// The answer of a peer that is gone takes the whole of the timeout, so
	// the probe runs beside the writer and the later ones are skipped while
	// it runs.
	probing atomic.Bool
	// eventSeq is the sequence number of the event that is being delivered.
	//
	// It is the number that every frame of the event carries, and it is zero
	// when no event is being delivered.
	eventSeq int64
	// since is the number of the last event that the client received before
	// it connected.
	//
	// It is zero when the client knows nothing, and the events that came
	// after it are replayed to the client when it opens its first channel.
	since int64
	// replayed tells that the events that came after the number of the
	// client have been given to it.
	//
	// The replay happens once per connection: the client that stays
	// connected hears of the events as they are made, and the ones it
	// missed are the ones of the window before it came back.
	replayed bool
}

// clientChannel is a channel of a connection.
type clientChannel struct {
	id   string
	name string
	// spec describes the channel.
	spec channelSpec
	// params holds the parameters the client sent with the channel.
	params channelParams
	// userListMu guards the memberships of a list, which the writer of the
	// connection refreshes while the reader replays events to it.
	userListMu sync.RWMutex
	// disabled marks a channel whose policy turned it off.
	//
	// The upstream channels that a policy turns off stay connected but
	// receive no note.
	disabled bool
}

// userListRules returns the memberships of the list the channel watches.
func (ch *clientChannel) userListRules() map[string]bool {
	ch.userListMu.RLock()
	defer ch.userListMu.RUnlock()
	return ch.params.UserList
}

// setUserListRules replaces the memberships of the list the channel watches.
func (ch *clientChannel) setUserListRules(rules map[string]bool) {
	ch.userListMu.Lock()
	ch.params.UserList = rules
	ch.userListMu.Unlock()
}

// channelParams holds the parameters a client may send with a channel.
type channelParams struct {
	// WithRenotes keeps the notes that are pure renotes.
	WithRenotes bool
	// WithFiles keeps only the notes that hold files.
	WithFiles bool
	// WithBots keeps the notes of bot accounts.
	WithBots bool
	// WithReplies keeps the replies to the notes of other users.
	WithReplies bool
	// ChannelID names the channel the channel watches.
	ChannelID string
	// ClipID names the clip the channel watches.
	ClipID string
	// GameID names the game of reversi the channel watches.
	GameID string
	// OtherID names the account on the other side of a conversation.
	OtherID string
	// RoomID names the chat room the channel watches.
	RoomID string
	// Antenna holds the rules of the antenna the channel watches.
	//
	// The upstream backend matches the notes of an antenna when they are
	// written; the port matches them when they arrive, so the rules are
	// read once when the channel opens.
	Antenna *antenna.Rules
	// ListID names the list the channel watches.
	ListID string
	// UserList holds the members of the list and whether their replies
	// belong to its timeline.
	UserList map[string]bool
	// RoleID names the role the channel watches.
	RoleID string
	// Tags holds the groups of hashtags the channel watches.
	//
	// A note belongs to the channel when it holds every tag of one of the
	// groups.
	Tags [][]string
}

// readLoop reads the messages of the client until the connection ends, and
// answers with the reason it ended.
func (c *connection) readLoop(ctx context.Context) error {
	for {
		typ, data, err := c.conn.Read(ctx)
		if err != nil {
			return err
		}
		if typ != websocket.MessageText {
			continue
		}

		c.touch()

		if err := c.handle(ctx, data); err != nil {
			c.server.logger.Error("handle the message of the stream", "error", err)
		}
	}
}

// handle handles one message of the client.
//
// The messages are the ones of the upstream backend: the client asks for a
// channel, lets it go, sends a message to it or watches a note.
func (c *connection) handle(ctx context.Context, data []byte) error {
	var message struct {
		Type string          `json:"type"`
		Body json.RawMessage `json:"body"`
	}
	if err := json.Unmarshal(data, &message); err != nil {
		return nil
	}

	switch message.Type {
	case "connect":
		return c.connect(ctx, message.Body)
	case "disconnect":
		c.disconnect(message.Body)
	case "channel", "ch":
		return c.handleChannelMessage(ctx, message.Body)
	case "s", "sr", "subNote":
		c.watchNote(message.Body, true)
	case "un", "unsubNote":
		c.watchNote(message.Body, false)
	case "readNotification":
		return c.readNotifications(ctx)
	case "ping", "h":
		// The upstream backend answers the heartbeat of the client with a
		// pong.
		//
		// The clients of the stream send the heartbeat as a message rather
		// than as a ping of the WebSocket, and the misskey-js library sends
		// it under two names.
		return c.sendControl(map[string]any{
			"type": "pong",
			"body": map[string]any{},
		})
	case "pong":
		// The pong of the client is a sign of life and nothing more: the
		// server answers a ping and not a pong.
		c.touch()
		return nil
	}
	return nil
}

// readNotifications marks the notifications of the account as read.
//
// The rules are the ones of the upstream Connection.onReadNotification, which
// reads every notification of the account.
func (c *connection) readNotifications(ctx context.Context) error {
	if c.user == nil {
		return nil
	}

	service := c.server.deps.Notifications
	return service.ReadAll(ctx, c.user.ID, false)
}

// handleChannelMessage handles a message the client sent to one of its
// channels.
//
// The rules are the ones of the upstream Connection.onChannelMessageRequested,
// which hands the message to the channel it names.
func (c *connection) handleChannelMessage(ctx context.Context, body json.RawMessage) error {
	var request struct {
		ID   string          `json:"id"`
		Type string          `json:"type"`
		Body json.RawMessage `json:"body"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return nil
	}
	if request.ID == "" || request.Type == "" || len(request.Body) == 0 {
		return nil
	}

	c.mu.Lock()
	ch := c.channels[request.ID]
	c.mu.Unlock()

	if ch == nil {
		return nil
	}

	// The upstream backend lets the channels of the measures of the instance
	// answer the request of their log.
	switch ch.name {
	case "serverStats", "queueStats":
		return c.handleStatsMessage(ch, request.Type, request.Body)
	case "reversiGame":
		return c.handleReversiGameMessage(ctx, ch, request.Type, request.Body)
	case "chatUser":
		if request.Type == "read" && c.user != nil && ch.params.OtherID != "" {
			c.server.deps.Chat.ReadUserMessage(c.user.ID, ch.params.OtherID)
		}
		return nil
	case "chatRoom":
		if request.Type == "read" && c.user != nil && ch.params.RoomID != "" {
			c.server.deps.Chat.ReadRoomMessage(c.user.ID, ch.params.RoomID)
		}
		return nil
	}

	return nil
}

// handleReversiGameMessage hands a message of a game of reversi to the
// service.
//
// The rules are the ones of the upstream ReversiGameChannel.onMessage: the
// moves, the readiness and the settings of a game come from the channel of
// the game rather than from an endpoint, and only an account that signed in
// may send them.
func (c *connection) handleReversiGameMessage(ctx context.Context, ch *clientChannel, messageType string, body json.RawMessage) error {
	if c.user == nil {
		return nil
	}

	switch messageType {
	case "ready":
		var ready bool
		if err := json.Unmarshal(body, &ready); err != nil {
			return nil
		}
		return c.server.deps.Reversi.GameReady(ctx, ch.params.GameID, c.user.ID, ready)
	case "updateSettings":
		var request struct {
			Key   string `json:"key"`
			Value any    `json:"value"`
		}
		if err := json.Unmarshal(body, &request); err != nil {
			return nil
		}
		if !reversi.IsValidUpdateKey(request.Key) || !reversi.IsValidUpdateValue(request.Key, request.Value) {
			return nil
		}
		return c.server.deps.Reversi.UpdateSettings(ctx, ch.params.GameID, c.user.ID, request.Key, request.Value)
	case "cancel":
		return c.server.deps.Reversi.CancelGame(ctx, ch.params.GameID, c.user.ID)
	case "putStone":
		var request struct {
			Pos any    `json:"pos"`
			ID  string `json:"id"`
		}
		if err := json.Unmarshal(body, &request); err != nil {
			return nil
		}
		pos, ok := integerOf(request.Pos)
		if !ok || request.ID == "" {
			return nil
		}
		return c.server.deps.Reversi.PutStone(ctx, ch.params.GameID, c.user.ID, pos, &request.ID)
	case "claimTimeIsUp":
		return c.server.deps.Reversi.CheckTimeout(ctx, ch.params.GameID)
	}
	return nil
}

// integerOf reads a number of JSON as an integer.
func integerOf(value any) (int, bool) {
	number, ok := value.(float64)
	if !ok || number != math.Trunc(number) {
		return 0, false
	}
	return int(number), true
}

// handleStatsMessage answers the request of the log of the measures.
//
// The rules are the ones of the upstream ServerStatsChannel.onMessage: the
// client asks for a number of measures, and the channel answers with the
// measures that were published.
func (c *connection) handleStatsMessage(ch *clientChannel, messageType string, body json.RawMessage) error {
	if messageType != "requestLog" {
		return nil
	}

	var request struct {
		ID     string `json:"id"`
		Length *int   `json:"length"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return nil
	}
	if request.ID == "" {
		return nil
	}

	length := request.Length
	if length == nil && ch.name == "queueStats" {
		// The upstream backend answers with fifty measures of the queues when
		// the client asks for none.
		fifty := 50
		length = &fifty
	}

	return c.send(map[string]any{
		"type": "channel",
		"body": map[string]any{
			"id":   ch.id,
			"type": "statsLog",
			"body": c.server.statsLog(ch.name, length),
		},
	})
}

// connect opens a channel of the connection.
//
// The rules are the ones of the upstream Connection.connectChannel.
func (c *connection) connect(ctx context.Context, body json.RawMessage) error {
	var request struct {
		ID      string         `json:"id"`
		Channel string         `json:"channel"`
		Params  map[string]any `json:"params"`
		Pong    *bool          `json:"pong"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return nil
	}
	if request.ID == "" || request.Channel == "" {
		return nil
	}

	spec, ok := channelSpecs[request.Channel]
	if !ok {
		return nil
	}

	// The channel needs a signed in user.
	if spec.RequireCredential && c.user == nil {
		return nil
	}

	// An application may only call the channels its permissions allow.
	if c.token != nil {
		if spec.Kind != "" && !hasPermission(c.token.Permission, spec.Kind) {
			return nil
		}
		if spec.Kind == "" && spec.RequireCredential {
			return nil
		}
	}

	// The administrative channels hear of the reports and the measures of
	// the instance, and every connection of the account hears of the same
	// events. The check of the token above asks a session for nothing, so
	// the channels ask for the privilege of the account here.
	if spec.RequireModerator {
		moderator, err := c.isModerator(ctx)
		if err != nil {
			return err
		}
		if !moderator {
			return nil
		}
	}

	c.mu.Lock()
	// A channel that is already open is closed first.
	delete(c.channels, request.ID)

	if len(c.channels) >= maxChannelsPerConnection {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()

	params := channelParams{
		WithRenotes: boolParam(request.Params, "withRenotes", true),
		WithFiles:   boolParam(request.Params, "withFiles", false),
		WithBots:    boolParam(request.Params, "withBots", true),
		WithReplies: boolParam(request.Params, "withReplies", false),
	}

	// The channel of the timeline of a role watches one role.
	//
	// The upstream backend refuses the channel when the client names no role
	// or when the role is not public and explorable.
	if request.Channel == "roleTimeline" {
		roleID, _ := request.Params["roleId"].(string)
		if roleID == "" {
			return nil
		}
		available, err := c.server.roleAvailable(ctx, roleID)
		if err != nil {
			return err
		}
		if !available {
			return nil
		}
		params.RoleID = roleID
	}

	// The channel of a channel watches one channel.
	//
	// The upstream backend keeps the channel open when the client names no
	// channel, so it receives no note at all.
	if request.Channel == "channel" {
		channelID, _ := request.Params["channelId"].(string)
		params.ChannelID = channelID
	}

	// The channel of a clip watches one clip.
	//
	// The upstream backend refuses the channel when the client names no clip,
	// when the clip is not there, and when the clip is not public and the
	// caller is not its owner. The refusal is silent: the upstream
	// connectChannel drops a channel whose init answers false, so the client
	// that asked for it is never told that it connected.
	if request.Channel == "clip" {
		clipID, _ := request.Params["clipId"].(string)
		if clipID == "" {
			return nil
		}
		if _, err := c.server.deps.Clips.Read(ctx, clipID, c.user); err != nil {
			if errors.Is(err, clip.ErrNoSuchClip) {
				return nil
			}
			return err
		}
		params.ClipID = clipID
	}

	// The channel of a game of reversi watches one game.
	//
	// The upstream backend refuses the channel when the client names no
	// game, and it does not check that the game is there: the game may
	// still be on its way to the instance that stores it.
	if request.Channel == "reversiGame" {
		gameID, _ := request.Params["gameId"].(string)
		if gameID == "" {
			return nil
		}
		params.GameID = gameID
	}

	// The channel of a conversation watches one account.
	//
	// The upstream backend refuses the channel when the client names no
	// account, when the client signed in as nobody, and when the account is
	// the client itself.
	if request.Channel == "chatUser" {
		otherID, _ := request.Params["otherId"].(string)
		if otherID == "" || c.user == nil || otherID == c.user.ID {
			return nil
		}
		params.OtherID = otherID
	}

	// The channel of a room watches one room.
	//
	// The upstream backend refuses the channel when the client names no
	// room, when the room is not there, and when the client may not read the
	// timeline of it.
	if request.Channel == "chatRoom" {
		roomID, _ := request.Params["roomId"].(string)
		if roomID == "" || c.user == nil {
			return nil
		}
		room, err := c.server.deps.Chat.FindRoom(ctx, roomID)
		if err != nil {
			return err
		}
		if room == nil {
			return nil
		}
		allowed, err := c.server.deps.Chat.HasPermissionToViewRoomTimeline(ctx, c.user.ID, room)
		if err != nil {
			return err
		}
		if !allowed {
			return nil
		}
		params.RoomID = roomID
	}

	// The channel of an antenna watches one antenna of the caller.
	//
	// The upstream backend refuses the channel when the client names no
	// antenna, when the antenna is not there and when the antenna belongs to
	// another account. The refusal is silent, the way the one of the clip
	// channel is.
	if request.Channel == "antenna" {
		antennaID, _ := request.Params["antennaId"].(string)
		if antennaID == "" {
			return nil
		}
		found, err := c.server.deps.Antennas.Show(ctx, c.user.ID, antennaID)
		if err != nil {
			if errors.Is(err, antenna.ErrNoSuchAntenna) {
				return nil
			}
			return err
		}
		rules, err := c.server.deps.Antennas.RulesOf(ctx, found)
		if err != nil {
			return err
		}
		params.Antenna = rules
	}

	// The channel of a list watches one list of the caller.
	//
	// The upstream backend refuses the channel when the client names no
	// list or when the list belongs to another account. The refusal is
	// silent, the way the one of the clip channel is.
	if request.Channel == "userList" {
		listID, _ := request.Params["listId"].(string)
		if listID == "" || c.user == nil {
			return nil
		}
		if _, err := c.server.deps.UserLists.OfOwner(ctx, c.user.ID, listID); err != nil {
			if errors.Is(err, userlist.ErrNoSuchList) {
				return nil
			}
			return err
		}
		members, err := c.server.deps.UserLists.MembershipRules(ctx, listID)
		if err != nil {
			return err
		}
		params.ListID = listID
		params.UserList = members
	}

	// The channel of a hashtag watches a set of hashtags.
	//
	// The upstream backend refuses the channel when the client names no
	// group of hashtags or when a group holds no tag.
	if request.Channel == "hashtag" {
		tags, ok := stringGroupsParam(request.Params["q"])
		if !ok {
			return nil
		}
		params.Tags = tags
	}

	ch := &clientChannel{id: request.ID, name: request.Channel, spec: spec, params: params}

	// A policy may turn the channel off.
	//
	// The upstream channels that a policy turns off stay connected but
	// receive no note, because the policy is only read when the channel
	// opens.
	if spec.Policy != "" {
		policies, err := c.server.policiesOf(ctx, c.user)
		if err != nil {
			return err
		}
		if allowed, ok := policies[spec.Policy].(bool); ok && !allowed {
			ch.disabled = true
		}
	}

	c.mu.Lock()
	c.channels[request.ID] = ch
	c.mu.Unlock()

	// The answer of the subscription goes out before the replay, the way
	// the upstream backend answers the subscription of a channel before it
	// sends anything else: a client that reads its first frame as the
	// answer of the subscription does not survive a channel event that
	// arrives ahead of it.
	if request.Pong != nil && *request.Pong {
		if err := c.sendControl(map[string]any{
			"type": "connected",
			"body": map[string]any{"id": request.ID},
		}); err != nil {
			return err
		}
	}

	// The events that came after the number of the client are replayed to
	// it once, when it opens its first channel.
	//
	// The replay waits for a channel because a channel is what tells the
	// instance which events the client wants: an event of the timeline of
	// the home of an account is of no use to a client that watches no
	// timeline. The client of this port opens its channels right after the
	// connection, and the events that came in between are the ones that the
	// replay of the window holds anyway.
	c.replay(ctx)

	return nil
}

// replay gives the client the events that came after the number it knows.
//
// The events are the ones of the window of the replay, and they are given to
// the client the way the events of the instance are given to it: through the
// delivery of the connection, so that the filters of the client are the ones
// that decide what it hears of.
//
// The replay happens once per connection. A client that stays connected hears
// of the events as they are made, and the ones it missed are the ones of the
// window before it came back.
//
// A client that knows nothing is given nothing: the number of zero is the
// number of a client that has received no event, and the events of the whole
// window are not what such a client asked for.
func (c *connection) replay(ctx context.Context) {
	c.mu.Lock()
	if c.replayed || c.since <= 0 {
		c.mu.Unlock()
		return
	}
	c.replayed = true
	since := c.since
	c.mu.Unlock()

	gap, err := c.server.hub.Replay(ctx, since, func(event stream.Event) {
		if err := c.deliver(ctx, event); err != nil {
			c.server.logger.Error("deliver a replayed event of the stream", "error", err)
		}
	})
	if err != nil {
		c.server.logger.Error("read the events of the replay", "error", err)
	}
	if gap {
		// The events that the client missed are not in the window of the log
		// any more, and the instance cannot tell it what they were. The
		// client is told that it has to ask for the state rather than keep
		// the timeline it holds with a hole in it.
		c.server.logger.Warn("the replay of the stream does not hold the events that the client missed",
			"since", since, "sequence", c.server.hub.Sequence())
		c.notifyReplayGap()
	}
}

// disconnect closes a channel of the connection.
func (c *connection) disconnect(body json.RawMessage) {
	var request struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return
	}

	c.mu.Lock()
	delete(c.channels, request.ID)
	c.mu.Unlock()
}

// watchNote watches a note, so that the connection hears of its changes.
//
// The rules are the ones of the upstream Connection.onSubscribeNote: the
// oldest watch is dropped when the connection watches too many notes.
func (c *connection) watchNote(body json.RawMessage, watch bool) {
	var request struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return
	}
	if request.ID == "" {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if watch {
		current := c.watched[request.ID]
		if current == 0 && len(c.watched) >= maxSubscribingNotesPerConnection {
			// The oldest watch is dropped, so that the new one fits.
			if len(c.order) > 0 {
				oldest := c.order[0]
				c.order = c.order[1:]
				delete(c.watched, oldest)
			}
		} else {
			// The watch is moved to the end, so that the oldest one is
			// dropped the next time.
			c.dropOrder(request.ID)
		}

		c.watched[request.ID] = current + 1
		c.order = append(c.order, request.ID)
		return
	}

	current, known := c.watched[request.ID]
	if !known {
		return
	}
	if current > 1 {
		c.watched[request.ID] = current - 1
		return
	}
	delete(c.watched, request.ID)
	c.dropOrder(request.ID)
}

// dropOrder removes the identifier from the order of the watched notes.
func (c *connection) dropOrder(id string) {
	for i, item := range c.order {
		if item == id {
			c.order = append(c.order[:i], c.order[i+1:]...)
			return
		}
	}
}

// writeLoop writes the events of the channels to the connection.
func (c *connection) writeLoop(ctx context.Context) {
	sub := c.server.hub.Subscribe()
	defer sub.Close()

	refresh := time.NewTicker(refreshInterval)
	defer refresh.Stop()

	userLists := time.NewTicker(userListRefreshInterval)
	defer userLists.Stop()

	heartbeat := time.NewTicker(pingInterval)
	defer heartbeat.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-refresh.C:
			if c.viewer != nil {
				if err := c.viewer.refresh(ctx); err != nil {
					c.server.logger.Error("read the state of the caller", "error", err)
				}
			}
		case <-userLists.C:
			c.refreshUserLists(ctx)
		case <-heartbeat.C:
			// The upstream backend closes the connections that were not
			// heard from for two minutes.
			idle := time.Since(c.lastSeen())
			if idle > idleTimeout {
				c.server.logger.Info("close a stream that was not heard from", "idle", idle)
				_ = c.conn.Close(websocket.StatusNormalClosure, "Connection timed out")
				return
			}

			// A client that has not spoken for the interval is poked with
			// the message of the upstream backend and with a ping of the
			// protocol.
			//
			// The poke is a message because the clients of the instance
			// know it and answer it, and the ping is a control frame that a
			// browser answers without the code of the application: a tab
			// whose timers are paused keeps answering the ping, so the
			// connection that answers one of the two is still heard from.
			if c.quiet() < pingInterval {
				continue
			}
			c.probe(ctx)
			if err := c.sendControl(map[string]any{
				"type": "ping",
				"body": map[string]any{},
			}); err != nil {
				return
			}
		case f, ok := <-c.out:
			if !ok {
				return
			}
			if err := c.write(ctx, f); err != nil {
				return
			}
			// The states that were held back while the queue was full
			// are written now that it has room again.
			c.writeLatest(ctx)
		case f, ok := <-c.urgent:
			if !ok {
				return
			}
			// The urgent frame is written even though the queue is
			// full: the client must know that it missed something.
			if err := c.write(ctx, f); err != nil {
				return
			}
		case event, ok := <-sub.Events():
			if !ok {
				return
			}
			if err := c.deliver(ctx, event); err != nil {
				c.server.logger.Error("deliver the event of the stream", "error", err)
			}
		}
	}
}

// refreshUserLists reads the members of every list the connection watches.
//
// The upstream backend reads them every five seconds, so a member that is
// added or removed reaches the open connections without a reconnect.
func (c *connection) refreshUserLists(ctx context.Context) {
	c.mu.Lock()
	channels := make([]*clientChannel, 0, len(c.channels))
	for _, ch := range c.channels {
		if ch.name == "userList" && ch.params.ListID != "" {
			channels = append(channels, ch)
		}
	}
	c.mu.Unlock()

	for _, ch := range channels {
		members, err := c.server.deps.UserLists.MembershipRules(ctx, ch.params.ListID)
		if err != nil {
			c.server.logger.Error("read the members of the list of the stream", "error", err)
			continue
		}
		ch.setUserListRules(members)
	}
}

// deliver sends an event to the channels that want it.
func (c *connection) deliver(ctx context.Context, event stream.Event) error {
	// The sequence number of the event is remembered while it is delivered,
	// and every frame that the delivery makes carries it. A client keeps the
	// number of the last frame it received and sends it back when it
	// connects again, and the instance replays the events that came after
	// it.
	//
	// The number is set for the whole of the delivery and not for each of
	// the frames of it, because every frame of one event carries the same
	// number: the number is the number of the event and not the number of
	// the frame.
	c.setSeq(event.Seq)

	switch event.Type {
	case string(stream.DeliveryNotes):
		return c.deliverNote(ctx, event)
	case string(stream.DeliveryNote):
		return c.deliverNoteEvent(ctx, event)
	case string(stream.DeliveryMain):
		return c.deliverMain(ctx, event)
	case string(stream.DeliveryDrive):
		return c.deliverDrive(ctx, event)
	case string(stream.DeliveryClip):
		return c.deliverClip(ctx, event)
	case string(stream.DeliveryReversi):
		return c.deliverReversi(ctx, event)
	case string(stream.DeliveryReversiGame):
		return c.deliverReversiGame(ctx, event)
	case string(stream.DeliveryChatUser):
		return c.deliverChatUser(ctx, event)
	case string(stream.DeliveryChatRoom):
		return c.deliverChatRoom(ctx, event)
	case string(stream.DeliveryRoleTimeline):
		return c.deliverRoleTimeline(ctx, event)
	case string(stream.DeliveryStats), string(stream.DeliveryQueueStats):
		return c.deliverStats(ctx, event)
	case string(stream.DeliveryBroadcast):
		return c.deliverBroadcast(ctx, event)
	case string(stream.DeliveryAdmin):
		return c.deliverAdmin(ctx, event)
	case string(stream.DeliveryInternal):
		return c.deliverInternal(ctx, event)
	}

	// An event of a delivery that the dispatcher does not know is dropped
	// with a notice in the log, and not in silence: an event that nobody
	// delivers is a fact that the operator of the instance has to read.
	if c.server.logger != nil {
		c.server.logger.Warn("the event of the stream has a delivery that the dispatcher does not know", "delivery", event.Type)
	}
	return nil
}

// deliverBroadcast sends an event to every connection of the instance.
//
// The upstream backend sends the events of the broadcast to every connection,
// without the envelope the channels use.
func (c *connection) deliverBroadcast(_ context.Context, event stream.Event) error {
	change, ok := event.Body.(stream.BroadcastStreamEvent)
	if !ok {
		return nil
	}

	return c.send(map[string]any{
		"type": change.Type,
		"body": change.Body,
	})
}

// deliverAdmin sends an event of the channel of the administrators to the
// connection.
//
// The upstream backend sends the events of the administrators in the envelope
// of a channel, the way it sends the notes of the timelines.
func (c *connection) deliverAdmin(_ context.Context, event stream.Event) error {
	change, ok := event.Body.(stream.AdminStreamEvent)
	if !ok {
		return nil
	}

	// An event that names one account is for that account, and an event that
	// names none - the report of an abuse, which is about another account -
	// is for every account of the channel.
	if change.UserID != "" && (c.user == nil || c.user.ID != change.UserID) {
		return nil
	}
	moderator, err := c.isModerator(context.Background())
	if err != nil {
		return err
	}
	if !moderator {
		return nil
	}

	c.mu.Lock()
	channels := make([]*clientChannel, 0, len(c.channels))
	for _, ch := range c.channels {
		channels = append(channels, ch)
	}
	c.mu.Unlock()

	for _, ch := range channels {
		if ch.name != "admin" {
			continue
		}
		if err := c.send(map[string]any{
			"type": "channel",
			"body": map[string]any{
				"id":   ch.id,
				"type": change.Type,
				"body": change.Body,
			},
		}); err != nil {
			return err
		}
	}

	return nil
}

// deliverRoleTimeline sends a note to the connections that watch the timeline
// of the role.
//
// The upstream backend sends the notes of the timeline of a role in the
// envelope of a channel, the way it sends the notes of the timelines.
func (c *connection) deliverRoleTimeline(ctx context.Context, event stream.Event) error {
	change, ok := event.Body.(stream.RoleTimelineStreamEvent)
	if !ok {
		return nil
	}

	c.mu.Lock()
	channels := make([]*clientChannel, 0, len(c.channels))
	for _, ch := range c.channels {
		channels = append(channels, ch)
	}
	c.mu.Unlock()

	var (
		body     any
		prepared bool
	)

	for _, ch := range channels {
		if ch.name != "roleTimeline" || ch.params.RoleID != change.RoleID {
			continue
		}

		if change.Type != "note" {
			if err := c.send(map[string]any{
				"type": "channel",
				"body": map[string]any{
					"id":   ch.id,
					"type": change.Type,
					"body": change.Body,
				},
			}); err != nil {
				return err
			}
			continue
		}

		packed, ok := change.Body.(map[string]any)
		if !ok {
			continue
		}

		// The role may not be watched any more.
		available, err := c.server.roleAvailable(ctx, change.RoleID)
		if err != nil {
			return err
		}
		if !available {
			continue
		}

		// Only the public notes join the timeline of a role.
		if noteString(packed, "visibility") != "public" {
			continue
		}

		// The author of the note, of the note it renotes or of the note it
		// replies to needs the caller to sign in.
		if c.requireSignin(packed) {
			continue
		}

		if c.isNoteMutedOrBlocked(packed) {
			continue
		}

		if !prepared {
			prepared = true

			filtered, send, err := c.filter(ctx, packed)
			if err != nil {
				return err
			}
			if !send {
				// The content of the note is hidden from the caller, so no
				// channel of the connection receives it.
				return nil
			}

			body, err = c.render(ctx, filtered)
			if err != nil {
				return err
			}
		}

		if err := c.send(map[string]any{
			"type": "channel",
			"body": map[string]any{
				"id":   ch.id,
				"type": "note",
				"body": body,
			},
		}); err != nil {
			return err
		}
	}

	return nil
}

// deliverStats sends the measures of the instance to the connection.
//
// The upstream backend sends the measures of the instance in the envelope of a
// channel, the way it sends the notes of the timelines.
func (c *connection) deliverStats(_ context.Context, event stream.Event) error {
	change, ok := event.Body.(stream.StatsEvent)
	if !ok {
		return nil
	}

	c.mu.Lock()
	channels := make([]*clientChannel, 0, len(c.channels))
	for _, ch := range c.channels {
		channels = append(channels, ch)
	}
	c.mu.Unlock()

	for _, ch := range channels {
		if ch.name != change.Type {
			continue
		}
		if err := c.send(map[string]any{
			"type": "channel",
			"body": map[string]any{
				"id":   ch.id,
				"type": "stats",
				"body": change.Body,
			},
		}); err != nil {
			return err
		}
	}

	return nil
}

// deliverDrive sends a change of the drive to the connection.
//
// The upstream backend sends the changes of the drive of an account in the
// envelope of a channel, the way it sends the notes of the timelines.
func (c *connection) deliverDrive(_ context.Context, event stream.Event) error {
	change, ok := event.Body.(stream.DriveStreamEvent)
	if !ok {
		return nil
	}

	if c.user == nil || c.user.ID != change.UserID {
		return nil
	}

	c.mu.Lock()
	channels := make([]*clientChannel, 0, len(c.channels))
	for _, ch := range c.channels {
		channels = append(channels, ch)
	}
	c.mu.Unlock()

	for _, ch := range channels {
		if ch.name != "drive" {
			continue
		}
		if err := c.send(map[string]any{
			"type": "channel",
			"body": map[string]any{
				"id":   ch.id,
				"type": change.Type,
				"body": change.Body,
			},
		}); err != nil {
			return err
		}
	}

	return nil
}

// deliverClip sends a change of a clip to the connections that watch it.
//
// The upstream backend sends the changes of a clip in the envelope of a
// channel, the way it sends the notes of the timelines, and the payload of
// them is nothing: a client that hears of a change asks the instance for the
// clip rather than reading it out of the event.
//
// The subscription of the channel is what holds the clip open, so an event of
// a clip that the connection does not watch is not sent.
func (c *connection) deliverClip(_ context.Context, event stream.Event) error {
	change, ok := event.Body.(stream.ClipStreamEvent)
	if !ok {
		return nil
	}

	c.mu.Lock()
	channels := make([]*clientChannel, 0, len(c.channels))
	for _, ch := range c.channels {
		channels = append(channels, ch)
	}
	c.mu.Unlock()

	for _, ch := range channels {
		if ch.name != "clip" || ch.params.ClipID != change.ClipID {
			continue
		}
		if err := c.send(map[string]any{
			"type": "channel",
			"body": map[string]any{
				"id":   ch.id,
				"type": change.Type,
				"body": nil,
			},
		}); err != nil {
			return err
		}
	}

	return nil
}

// deliverReversi sends an event of the reversi channel of an account.
func (c *connection) deliverReversi(_ context.Context, event stream.Event) error {
	change, ok := event.Body.(stream.ReversiStreamEvent)
	if !ok {
		return nil
	}
	if c.user == nil || c.user.ID != change.UserID {
		return nil
	}

	return c.sendToChannels("reversi", func(*clientChannel) bool { return true }, change.Type, change.Body)
}

// deliverReversiGame sends an event of one game of reversi.
func (c *connection) deliverReversiGame(_ context.Context, event stream.Event) error {
	change, ok := event.Body.(stream.ReversiGameStreamEvent)
	if !ok {
		return nil
	}

	return c.sendToChannels("reversiGame", func(ch *clientChannel) bool {
		return ch.params.GameID == change.GameID
	}, change.Type, change.Body)
}

// deliverChatUser sends an event of a one-to-one conversation.
func (c *connection) deliverChatUser(_ context.Context, event stream.Event) error {
	change, ok := event.Body.(stream.ChatUserStreamEvent)
	if !ok {
		return nil
	}
	if c.user == nil || c.user.ID != change.UserID {
		return nil
	}

	return c.sendToChannels("chatUser", func(ch *clientChannel) bool {
		return ch.params.OtherID == change.OtherID
	}, change.Type, change.Body)
}

// deliverChatRoom sends an event of a chat room.
func (c *connection) deliverChatRoom(_ context.Context, event stream.Event) error {
	change, ok := event.Body.(stream.ChatRoomStreamEvent)
	if !ok {
		return nil
	}

	return c.sendToChannels("chatRoom", func(ch *clientChannel) bool {
		return ch.params.RoomID == change.RoomID
	}, change.Type, change.Body)
}

// sendToChannels sends an event to the channels of a name the filter keeps.
func (c *connection) sendToChannels(name string, keep func(*clientChannel) bool, eventType string, body any) error {
	c.mu.Lock()
	channels := make([]*clientChannel, 0, len(c.channels))
	for _, ch := range c.channels {
		channels = append(channels, ch)
	}
	c.mu.Unlock()

	for _, ch := range channels {
		if ch.name != name || !keep(ch) {
			continue
		}
		if err := c.send(map[string]any{
			"type": "channel",
			"body": map[string]any{
				"id":   ch.id,
				"type": eventType,
				"body": body,
			},
		}); err != nil {
			return err
		}
	}
	return nil
}

// deliverMain sends an event of the main channel to the connection.
//
// Every main channel of the connection hears the event, and it hears it in
// the envelope that the channels use: the answer names the identifier of the
// channel, because the client routes the frame to the connection that holds
// that identifier. The upstream backend wraps the event the same way
// (packages/backend/src/server/api/stream/channel.ts, sendMessageToWs).
func (c *connection) deliverMain(_ context.Context, event stream.Event) error {
	change, ok := event.Body.(stream.MainStreamEvent)
	if !ok {
		return nil
	}

	if c.user == nil || c.user.ID != change.UserID {
		return nil
	}

	c.mu.Lock()
	channels := make([]*clientChannel, 0, len(c.channels))
	for _, ch := range c.channels {
		channels = append(channels, ch)
	}
	c.mu.Unlock()

	for _, ch := range channels {
		if ch.name != "main" {
			continue
		}
		if err := c.send(map[string]any{
			"type": "channel",
			"body": map[string]any{
				"id":   ch.id,
				"type": change.Type,
				"body": change.Body,
			},
		}); err != nil {
			return err
		}
	}

	return nil
}

// deliverInternal reacts to a change of the instance.
//
// The upstream backend drops the followings it cached when a relation changes,
// so that the connection sees the relation right away.
func (c *connection) deliverInternal(ctx context.Context, event stream.Event) error {
	change, ok := event.Body.(stream.InternalEvent)
	if !ok {
		return nil
	}

	if c.viewer == nil || change.FollowerID != c.viewer.user.ID {
		return nil
	}

	return c.viewer.reloadFollowings(ctx)
}

// deliverNoteEvent sends a change of a note to the connection.
//
// The upstream backend sends the change of a note to the connections that
// watch the note.
func (c *connection) deliverNoteEvent(ctx context.Context, event stream.Event) error {
	change, ok := event.Body.(stream.NoteStreamEvent)
	if !ok {
		return nil
	}

	if auth.PrivateNotesRestricted(ctx) &&
		(change.Visibility == "followers" || change.Visibility == "specified") {
		return nil
	}

	if !c.watches(change.ID) {
		return nil
	}

	// The upstream backend only tells a caller about a note the caller may
	// see.
	if change.UserID != c.meID() {
		if change.Visibility == "specified" &&
			(c.meID() == "" || !containsString(change.VisibleUserIDs, c.meID())) {
			return nil
		}
		if change.Visibility == "followers" && !c.follows(change.UserID) {
			return nil
		}
	}
	if c.meID() == "" && c.viewerVisibility() == "none" {
		return nil
	}

	return c.send(map[string]any{
		"type": "noteUpdated",
		"body": map[string]any{
			"id":   change.ID,
			"type": change.Type,
			"body": maskVoter(change.Type, change.Body, c.meID()),
		},
	})
}

// maskVoter hides the account that voted in the poll of a note.
//
// The upstream backend tells the account that voted of its own vote and shows
// a made up account to everybody else, because a client uses the account to
// know whether the vote is its own.
//
// The vote of another account is no business of the client, so the account is
// hidden from every client but the one of the account that voted.
func maskVoter(kind string, body any, meID string) any {
	if kind != stream.EventNotePollVoted {
		return body
	}

	fields, ok := body.(map[string]any)
	if !ok {
		return body
	}

	voter, _ := fields["userId"].(string)
	if voter == meID {
		return body
	}

	masked := make(map[string]any, len(fields))
	for name, value := range fields {
		masked[name] = value
	}
	masked["userId"] = "xxxxx"

	return masked
}

// watches reports whether the connection watches the note.
func (c *connection) watches(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.watched[id]
	return ok
}

// deliverNote sends a new note to the channels that want it.
func (c *connection) deliverNote(ctx context.Context, event stream.Event) error {
	packed, ok := event.Body.(map[string]any)
	if !ok {
		return nil
	}

	c.mu.Lock()
	channels := make([]*clientChannel, 0, len(c.channels))
	for _, ch := range c.channels {
		channels = append(channels, ch)
	}
	c.mu.Unlock()

	var (
		body     any
		prepared bool
		// unchanged tells that the note was not changed for this
		// connection: the filter and the render left it as it was, and
		// the text that the hub wrote of it is the text of it.
		unchanged bool
	)

	for _, ch := range channels {
		if ch.spec.Accept == nil || ch.disabled {
			continue
		}
		if !ch.spec.Accept(ctx, c, ch, packed) {
			continue
		}

		if !prepared {
			prepared = true

			filtered, send, err := c.filter(ctx, packed)
			if err != nil {
				return err
			}
			if !send {
				return nil
			}

			body, err = c.render(ctx, filtered)
			if err != nil {
				return err
			}

			// The filter and the render clone the note only when they
			// change it, so a body that is the note itself is a body
			// that was not changed.
			unchanged = sameMap(body, packed)
		}

		// The text of the note was written when the hub published the
		// event, and every connection that receives the event writes
		// that text into the frame that it sends. The frame of this
		// connection is the text of the note and the name of the
		// channel of the connection, and the two are put together
		// without writing the note again.
		if unchanged && len(event.BodyJSON) > 0 {
			if err := c.sendRaw(event.BodyJSON, ch.id); err != nil {
				return err
			}
			continue
		}

		if err := c.send(map[string]any{
			"type": "channel",
			"body": map[string]any{
				"id":   ch.id,
				"type": "note",
				"body": body,
			},
		}); err != nil {
			return err
		}
	}

	return nil
}

// sameMap reports whether the two bodies are the same map.
//
// The filter of a note and the render of it clone the note only when they
// change it, so a body that is the note itself is a body that was not
// changed for the connection, and the text that the hub wrote of the note is
// the text of it.
//
// The comparison is of the identity of the maps and not of their contents: the
// contents of two maps that are equal are read one by one, and a note holds a
// good deal of them.
func sameMap(a, b any) bool {
	first, ok := a.(map[string]any)
	if !ok {
		return false
	}
	second, ok := b.(map[string]any)
	if !ok {
		return false
	}
	if len(first) == 0 && len(second) == 0 {
		return true
	}
	return reflect.ValueOf(first).Pointer() == reflect.ValueOf(second).Pointer()
}

// sendRaw hands a frame that was written before it was made to the writer of
// the connection.
//
// The frame is the text of the body of a note and the name of the channel of
// the connection. The text of the note was written when the hub published the
// event, and it is written again for every connection that receives it only
// when the note was changed for that connection.
//
// The fields of the frame are written in the order that the writing of a map
// writes them, which is the order of their names: the frame that was written
// before it was made must be the same bytes as the frame that the writing of
// the message would have made, byte for byte. The order is not a matter of
// taste: the window of the compression of the socket keeps the bytes of the
// frames that came before it, and the frames that are written the same way
// are the frames that compress the best.
//
// The number of the event is put into the frame here, because the number is
// the number of the event and the frame of a connection carries it.
func (c *connection) sendRaw(noteJSON []byte, channelID string) error {
	seq := c.seq()

	var buf []byte
	buf = append(buf, `{"body":{"body":`...)
	buf = append(buf, noteJSON...)
	buf = append(buf, `,"id":`...)
	buf = strconv.AppendQuote(buf, channelID)
	buf = append(buf, `,"type":"note"}`...)
	if seq > 0 {
		buf = append(buf, `,"seq":`...)
		buf = strconv.AppendInt(buf, seq, 10)
	}
	buf = append(buf, `,"type":"channel"}`...)

	return c.sendFrame(frame{raw: buf})
}

// filter hides the content of the note the caller may not see.
//
// The rules are the ones of the upstream NoteStreamingHidingService.
func (c *connection) filter(ctx context.Context, packed map[string]any) (map[string]any, bool, error) {
	service := c.server.deps.Notes
	return service.StreamFilter(ctx, packed, c.meID(), c.follows)
}

// render adds the reaction of the caller to the note a pure renote renotes.
//
// The rules are the ones of the upstream NoteEntityService.
func (c *connection) render(ctx context.Context, packed map[string]any) (any, error) {
	if c.user == nil {
		return packed, nil
	}

	service := c.server.deps.Notes
	withReaction, err := service.WithMyRenoteReaction(ctx, packed, c.user)
	if err != nil {
		return nil, err
	}
	return withReaction, nil
}

// frame is one frame of the stream.
//
// A frame is either a message that is written when it reaches the writer, or
// a text that was written before the frame was made.
//
// The text of a frame that was written before it is made is the text of the
// body of a note that many connections write: the note is written once, when
// the hub publishes it, and every connection that receives it writes the text
// of the note into the frame that it sends to its client. The frame of a
// connection is the text of the note and the name of the channel of the
// connection, and the two are put together without writing the note again.
type frame struct {
	// message is the frame that is not written yet.
	message map[string]any

	// raw is the text of the frame, and it is empty for a frame that is
	// written when it reaches the writer.
	raw []byte
}

// frameOf makes a frame of a message.
func frameOf(message map[string]any) frame {
	return frame{message: message}
}

// bytes answers with the text of the frame.
//
// The text of a frame that was written before it was made is the text that
// was made, and the text of the other frames is the text of the message.
func (f frame) bytes() []byte {
	if f.raw != nil {
		return f.raw
	}
	return mustJSON(f.message)
}

// send hands a message to the writer of the connection.
//
// The upstream backend closes a connection whose buffer grows, because a
// client that does not read its messages holds up the others.
//
// This port does not close it. A client that does not read its messages is a
// client that is slow, and closing it costs the client the whole of its
// session: it has to connect again, and it has to ask the instance for
// everything that it missed, and the instance has to answer all of it. The
// client is told that it missed something instead, and it asks the instance
// for what it missed, and the connection stays.
//
// The queue of the connection is read in three steps:
//
//  1. The message goes into the queue, and the connection is written as
//     usual.
//
//  2. The queue is nearly full, and the message is a state rather than an
//     occurrence: the state replaces the last state of its kind, and the
//     client is given the last one. The statistics of the instance and the
//     change of a note are states, and the client reads the last value of
//     them rather than every value.
//
//  3. The queue is full, and the message is an occurrence: the client is
//     told that it missed something, once, and the message is dropped. The
//     occurrence itself is not written: the queue is full of the messages
//     that came before it, and the client will ask the instance for the
//     state of the world rather than for the events that led to it.
func (c *connection) send(message map[string]any) error {
	return c.sendFrame(frameOf(message))
}

// sendControl hands a message that is not an event to the writer of the
// connection.
//
// The answer of the handshake, the answer of a channel and the heartbeat of
// the connection are not events, and a number of the event on them would tell
// the client that it knows an event that it does not know.
func (c *connection) sendControl(message map[string]any) error {
	return c.sendFrame(frame{raw: mustJSON(message)})
}

// sendFrame hands a frame to the writer of the connection.
//
// The frame carries the sequence number of the event that it is part of. The
// number is zero for the frames that are not part of an event - the answer of
// the handshake, the answer of a channel - and the client keeps the number of
// the last frame that carried one.
//
// A frame that was written before it was made carries its number already, and
// the number is put into it here.
func (c *connection) sendFrame(f frame) error {
	if f.raw == nil {
		if seq := c.seq(); seq > 0 {
			f.message["seq"] = seq
		}
	}

	select {
	case c.out <- f:
		return nil
	default:
	}

	// The queue is full. The frame may be a state, and a state may be
	// replaced by the one that came after it.
	if kind, ok := stateOf(f.message); ok {
		c.mu.Lock()
		c.latest[kind] = f
		c.mu.Unlock()
		return nil
	}

	// The queue is full and the message is an occurrence. The client is
	// told that it missed something, once.
	metrics.StreamOverflow()
	c.notifyOverflow()
	return nil
}

// stateOf answers with the kind of the message, when the message is a state.
//
// A state is a message that holds the last value of something that the client
// reads: the client reads the last value of it rather than every value, and
// a client that is behind may be given the last one rather than all of them.
//
// The kinds are the names of the events of the stream that are states. A
// message that is not one of them is an occurrence, and an occurrence is
// never replaced.
func stateOf(message map[string]any) (string, bool) {
	if message == nil {
		return "", false
	}

	kind, ok := message["type"].(string)
	if !ok {
		return "", false
	}

	switch kind {
	case "stats", "statsLog", "noteUpdated":
		return kind, true
	}
	return "", false
}

// notifyOverflow tells the client that it missed something.
//
// The message goes into the channel of the urgent messages, which is separate
// from the queue of the connection and which is read by the writer even when
// the queue is full: the client that is told may ask the instance for what it
// missed, and the client that is not told keeps a timeline with a hole in it
// and no way of knowing that it has one.
//
// The message is written once. A second one would tell the client nothing
// that the first one did not tell it.
func (c *connection) notifyOverflow() {
	select {
	case c.urgent <- frameOf(map[string]any{
		"type": "overflow",
		"body": map[string]any{
			// The message tells the client that it must ask the
			// instance for the state of the world rather than for
			// the events that it missed.
			"reason": "the client does not read its messages",
		},
	}):
	default:
		// The client has already been told.
	}
}

// notifyReplayGap tells the client that the events it missed are gone.
//
// The message is the one of the overflow of the queue of the connection: the
// client that reads it asks the instance for the state of the world rather
// than for the events, which is the only answer that the instance has for a
// client whose events were trimmed out of the log.
func (c *connection) notifyReplayGap() {
	select {
	case c.urgent <- frameOf(map[string]any{
		"type": "overflow",
		"body": map[string]any{
			"reason": "the replay of the stream does not hold the events that the client missed",
		},
	}):
	default:
		// The client has already been told.
	}
}

// setSeq remembers the sequence number of the event that is being delivered.
func (c *connection) setSeq(seq int64) {
	c.mu.Lock()
	c.eventSeq = seq
	c.mu.Unlock()
}

// seq answers with the sequence number of the event that is being delivered.
func (c *connection) seq() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.eventSeq
}

// writeLatest writes the states that were held back while the queue of the
// connection was full.
//
// The states are the last value of the things that the client reads, and a
// client that was behind is given the last one rather than all of them. They
// are written when the queue has room again, and they are written once each:
// a state that is replaced before it is written is never written at all.
//
// The states are written after the queue and not before it, because the
// order of the frames of a connection is the order of the events, and a state
// that is written before the occurrences that came before it would be a
// state that is older than what the client already knows.
func (c *connection) writeLatest(ctx context.Context) {
	c.mu.Lock()
	if len(c.latest) == 0 {
		c.mu.Unlock()
		return
	}

	held := c.latest
	c.latest = map[string]frame{}
	c.mu.Unlock()

	for _, f := range held {
		if err := c.write(ctx, f); err != nil {
			return
		}
	}
}

// write writes a frame to the connection.
//
// The write is not a sign of life: the connection is alive as long as the
// client says something, and the write of the server is the server talking to
// itself.
func (c *connection) write(ctx context.Context, f frame) error {
	writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	return c.conn.Write(writeCtx, websocket.MessageText, f.bytes())
}

// touch records that the connection was heard from.
func (c *connection) touch() {
	c.mu.Lock()
	c.lastActive = time.Now()
	c.mu.Unlock()
}

// lastSeen returns the moment the connection was last heard from.
//
// The text messages of the client are recorded in lastActive, and the answers
// to the pings of the protocol are recorded in pongAt: the later one is the
// moment the connection was last heard from.
//
// The writes of the server are not a moment of the connection: a connection
// that the server pokes every twenty seconds is heard from by nobody, and it
// must still be closed after the two minutes that the upstream backend closes
// it after.
func (c *connection) lastSeen() time.Time {
	c.mu.Lock()
	seen := c.lastActive
	c.mu.Unlock()

	if nanos := c.pongAt.Load(); nanos > 0 {
		if pong := time.Unix(0, nanos); pong.After(seen) {
			return pong
		}
	}
	return seen
}

// quiet returns how long the client has been quiet in the protocol of the
// stream.
//
// The answer of a ping of the protocol does not count: the poke of the
// application is sent to a client that has not spoken, and a browser in a
// background tab answers the ping of the protocol without doing anything of
// the application.
func (c *connection) quiet() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Since(c.lastActive)
}

// probe asks the peer to answer a ping of the protocol.
//
// The ping is a control frame, and every client of the protocol answers it
// without the code of the application. It is the only sign of life of a
// client whose timers are paused in a background tab, and the only sign of a
// connection that was half closed while the writes of the server still fit in
// the buffer of the socket.
//
// The probe runs beside the writer: the answer of a peer that is gone takes
// the whole of the timeout, and the events of the connection must keep
// flowing meanwhile. A probe that fails is not a close of the connection: the
// idle check of the write loop closes it when the pongs stop, the way it
// closes a client that stopped talking.
func (c *connection) probe(ctx context.Context) {
	if !c.probing.CompareAndSwap(false, true) {
		return
	}

	go func() {
		defer c.probing.Store(false)

		pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
		defer cancel()
		if err := c.conn.Ping(pingCtx); err != nil {
			return
		}
		c.pongAt.Store(time.Now().UnixNano())
	}()
}

// logClose writes the reason a connection ended, and counts the code of it.
//
// The code is the one of the close frame of the peer, and it is -1 for a
// connection that ended without one. The two are told apart because a peer
// that hung up without a close frame is the one a reader of the log looks
// for, and a close that the protocol names is a fact of the connection rather
// than a fault of it.
func (c *connection) logClose(err error) {
	code := int(websocket.CloseStatus(err))
	metrics.StreamClosed(code)

	switch {
	case code == int(websocket.StatusNormalClosure), code == int(websocket.StatusGoingAway):
		c.server.logger.Debug("the stream closed", "code", code)
	case errors.Is(err, context.Canceled):
		c.server.logger.Debug("the stream closed with the instance", "code", code)
	case errors.Is(err, websocket.ErrMessageTooBig):
		c.server.logger.Warn("the stream closed, a message of the client was too big", "code", code)
	case code == -1:
		c.server.logger.Info("the stream closed without a close frame", "error", err)
	default:
		c.server.logger.Warn("the stream closed with a code of the protocol", "code", code, "error", err)
	}
}

// meID returns the identifier of the caller, or an empty text for a visitor.
func (c *connection) meID() string {
	if c.user == nil {
		return ""
	}
	return c.user.ID
}

// isModerator reports whether the account of the connection holds the
// moderator privilege.
//
// The answer is read once for the connection, because the roles of an account
// are read from the database and a connection asks for the answer on every
// channel it opens.
func (c *connection) isModerator(ctx context.Context) (bool, error) {
	if c.user == nil {
		return false, nil
	}
	if c.moderator != nil {
		return *c.moderator, nil
	}

	moderator, err := c.server.deps.Users.IsModerator(ctx, c.user.ID)
	if err != nil {
		return false, err
	}
	c.moderator = &moderator
	return moderator, nil
}

// follows reports whether the caller follows the user.
func (c *connection) follows(id string) bool {
	if c.viewer == nil {
		return false
	}
	return c.viewer.follows(id)
}

// followsWithReplies reports whether the caller follows the user and wants
// its replies as well.
func (c *connection) followsWithReplies(id string) bool {
	if c.viewer == nil {
		return false
	}
	return c.viewer.followsWithReplies(id)
}

// followsChannel reports whether the caller follows the channel.
func (c *connection) followsChannel(id string) bool {
	if c.viewer == nil {
		return false
	}
	return c.viewer.followsChannel(id)
}

// mutedUsers returns the users the caller muted.
func (c *connection) mutedUsers() map[string]bool {
	if c.viewer == nil {
		return nil
	}
	return c.viewer.mutedUsers()
}

// blockedUsers returns the users that blocked the caller.
func (c *connection) blockedUsers() map[string]bool {
	if c.viewer == nil {
		return nil
	}
	return c.viewer.blockers()
}

// renoteMuting returns the users whose renotes the caller muted.
func (c *connection) renoteMuting() map[string]bool {
	if c.viewer == nil {
		return nil
	}
	return c.viewer.renoteMuting()
}

// mutedChannels returns the channels the caller muted.
func (c *connection) mutedChannels() map[string]bool {
	if c.viewer == nil {
		return nil
	}
	return c.viewer.mutedChannels()
}

// viewerVisibility tells who may read a note of a visitor.
func (c *connection) viewerVisibility() string {
	if c.viewer == nil {
		return ""
	}
	return c.viewer.visitorVisibility()
}

// boolParam reads a boolean parameter, the way the upstream backend reads it.
func boolParam(params map[string]any, name string, fallback bool) bool {
	if params == nil {
		return fallback
	}
	value, ok := params[name].(bool)
	if !ok {
		return fallback
	}
	return value
}

// stringGroupsParam reads a list of groups of texts out of the parameters of
// a channel.
//
// The rules are the ones of the upstream HashtagChannel, which refuses a
// channel whose query is not a list of groups of at least one tag.
func stringGroupsParam(value any) ([][]string, bool) {
	raw, ok := value.([]any)
	if !ok {
		return nil, false
	}

	out := make([][]string, 0, len(raw))
	for _, item := range raw {
		group, ok := item.([]any)
		if !ok || len(group) == 0 {
			return nil, false
		}

		tags := make([]string, 0, len(group))
		for _, tag := range group {
			text, ok := tag.(string)
			if !ok {
				return nil, false
			}
			tags = append(tags, text)
		}
		out = append(out, tags)
	}

	return out, true
}

// mustJSON renders a message as JSON.
func mustJSON(message map[string]any) []byte {
	raw, err := json.Marshal(message)
	if err != nil {
		return []byte("{}")
	}
	return raw
}
