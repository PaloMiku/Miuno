/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package streaming serves the stream of the instance.
//
// The stream is the WebSocket connection that the client uses to receive the
// notes of the timelines as they are written. The protocol is the one of the
// upstream backend: the client asks for a channel and the server sends the
// events of that channel.
package streaming

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/auth"
	"github.com/PaloMiku/miuno/internal/core/ratelimit"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/metrics"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The limits of a connection.
//
// The upstream backend names the same limits.
const (
	// maxChannelsPerConnection is the number of channels a connection may
	// hold at the same time.
	maxChannelsPerConnection = 32
	// maxSubscribingNotesPerConnection is the number of notes a connection
	// may watch at the same time.
	maxSubscribingNotesPerConnection = 1536
	// maxMessageSize is the size of the biggest message the server accepts.
	maxMessageSize = 1024 * 1024
	// maxPendingMessages is the number of messages that wait to be written
	// to a connection.
	//
	// The upstream backend closes a connection whose buffer grows past eight
	// mebibytes, because a client that does not read its messages holds up
	// the others.
	maxPendingMessages = 256
	// refreshInterval is the time between two refreshes of what the
	// connection knows about its user.
	refreshInterval = 10 * time.Second
	// userListRefreshInterval is the time between two reads of the members
	// of a list, the way the upstream backend reads them every five
	// seconds while a connection watches the stream of the list.
	userListRefreshInterval = 5 * time.Second
	// writeTimeout is the time the server waits for a write to finish.
	writeTimeout = 10 * time.Second
	// pingInterval is the time after which the server pokes a connection
	// that has not spoken for that long.
	//
	// The poke is a message of the stream and not a ping of the protocol,
	// because the upstream backend pokes with a message and the clients of
	// the instance know that message: the JavaScript API of a browser has no
	// call that sends a ping of the protocol, so a heartbeat of the
	// application is the one every client can answer.
	pingInterval = 20 * time.Second
	// pingTimeout is the time after which a ping of the protocol that the
	// peer did not answer is a peer that is gone.
	pingTimeout = 10 * time.Second
	// idleTimeout is the time after which the server closes a connection
	// that was not heard from.
	//
	// The upstream backend closes the connection that was not heard from for
	// two minutes.
	idleTimeout = 2 * time.Minute

	// handshakeWindow and handshakeLimit bound the handshakes of one address.
	//
	// A client opens one connection and keeps it, so a client that asks for
	// many connections in a minute is a client that is probing the instance
	// rather than a client that reads it. The limit counts the handshakes
	// before the token of the request is read, so a flood of connections
	// cannot turn into a flood of the database.
	handshakeWindow = time.Minute
	handshakeLimit  = 60

	// maxConnectionsPerAddress bounds the connections of one address.
	//
	// The address is read the way the limits read it, so a subscriber of the
	// sixth version of the protocol is one address: a caller that opens more
	// connections than the number is a caller that is probing the instance,
	// and it must not be able to hold every seat of it.
	maxConnectionsPerAddress = 64
)

// Server serves the WebSocket connections of the stream.
type Server struct {
	cfg    *config.Config
	pool   *db.Pool
	hub    *stream.Hub
	logger *slog.Logger

	// viewers holds the state of the users that the connections read, so
	// that the connections of one user read it once between two refreshes.
	viewers *viewerCache

	// deps holds the services of the instance, which the start up hands over
	// when the server is built.
	deps *api.Deps

	// statsMu guards the logs of the measures.
	statsMu sync.Mutex
	// statsLogs holds the measures that were published, by the name of the
	// channel they belong to.
	statsLogs map[string][]map[string]any

	// connections holds a seat for every connection the server serves, so
	// that a flood of upgrades cannot hold more file descriptors and
	// goroutines than the instance has room for.
	connections *connectionCounter

	// clientAddress reads the address of the caller of a request through the
	// chain of the proxies the instance believes.
	//
	// The stream is served before the middlewares of the API, so it reads the
	// address itself: a limit counted on the address of the proxy in front of
	// the instance would be one limit for every caller behind it.
	clientAddress func(*http.Request) string
}

// maxStreamConnections is the number of the connections of the stream the
// server serves at once. The number is the one of the connections a busy
// instance of the network holds, and a caller beyond it is refused, for a
// caller that is made to wait holds a connection of the HTTP server while
// it waits.
const maxStreamConnections = 1024

// connectionCounter bounds the connections of the stream.
//
// It is safe for concurrent use. A key that is empty is counted against the
// instance only, because a request without an address is not an address that
// every caller shares.
type connectionCounter struct {
	mu        sync.Mutex
	total     int
	perKey    map[string]int
	max       int
	maxPerKey int
}

func newConnectionCounter(max, maxPerKey int) *connectionCounter {
	return &connectionCounter{perKey: map[string]int{}, max: max, maxPerKey: maxPerKey}
}

// acquire takes a seat and reports whether one was free.
func (c *connectionCounter) acquire(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.total >= c.max {
		return false
	}
	if key != "" && c.perKey[key] >= c.maxPerKey {
		return false
	}
	c.total++
	if key != "" {
		c.perKey[key]++
	}
	return true
}

// release gives a seat back.
func (c *connectionCounter) release(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.total > 0 {
		c.total--
	}
	if key == "" {
		return
	}
	if c.perKey[key] <= 1 {
		delete(c.perKey, key)
		return
	}
	c.perKey[key]--
}

// NewServer returns a server for the stream.
//
// The hub holds the events of the instance. A nil hub means the hub of the
// backend, which the note domain publishes to. The address of a caller is read
// through clientAddress, which a nil value reads as the address of the
// connection.
func NewServer(cfg *config.Config, pool *db.Pool, hub *stream.Hub, logger *slog.Logger, deps *api.Deps, clientAddress func(*http.Request) string) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	if hub == nil {
		hub = stream.Default
	}
	return &Server{
		cfg:           cfg,
		pool:          pool,
		hub:           hub,
		logger:        logger,
		deps:          deps,
		viewers:       newViewerCache(refreshInterval),
		statsLogs:     map[string][]map[string]any{},
		connections:   newConnectionCounter(maxStreamConnections, maxConnectionsPerAddress),
		clientAddress: clientAddress,
	}
}

// Start publishes the measures of the instance.
//
// The upstream backend publishes the measures of the instance every two
// seconds and the measures of the queues every ten seconds.
func (s *Server) Start(ctx context.Context) {
	go s.publishServerStats(ctx)
	go s.publishQueueStats(ctx)
}

// Handler returns the handler that serves the stream.
//
// The upstream backend answers a request that is not a WebSocket request with
// the status 503, because the path of the stream must not be cached.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isWebSocketUpgrade(r) {
			w.Header().Set("Cache-Control", "private, max-age=0")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}

		s.serve(w, r)
	})
}

// isWebSocketUpgrade reports whether the request asks for a WebSocket.
//
// The handshake of the WebSocket protocol asks for the upgrade of the
// connection, the token of the connection and the version of the protocol.
func isWebSocketUpgrade(r *http.Request) bool {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return false
	}
	if !headerHasToken(r.Header.Get("Connection"), "upgrade") {
		return false
	}
	if r.Header.Get("Sec-WebSocket-Key") == "" {
		return false
	}
	return r.Header.Get("Sec-WebSocket-Version") == "13"
}

// originPatternsOf answers the origin patterns that the handshake accepts
// besides the host of the request.
func originPatternsOf(cfg *config.Config) []string {
	if cfg == nil {
		return nil
	}
	parsed, err := url.Parse(strings.TrimSpace(cfg.URL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil
	}

	origin := strings.ToLower(parsed.Scheme + "://" + parsed.Host)
	var pattern strings.Builder
	for _, r := range origin {
		switch r {
		case '*', '?', '[', ']', '\\':
			pattern.WriteByte('\\')
		}
		pattern.WriteRune(r)
	}
	return []string{pattern.String()}
}

// headerHasToken reports whether the header holds the token.
//
// The tokens of a header are separated by commas, and the name of a token is
// not case sensitive.
func headerHasToken(header, token string) bool {
	for _, part := range strings.Split(header, ",") {
		if strings.EqualFold(strings.TrimSpace(part), token) {
			return true
		}
	}
	return false
}

// serve serves one WebSocket connection.
func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	address := s.addressOf(r)
	if decision := s.checkHandshake(address); !decision.Allowed {
		retry := int(time.Until(decision.Reset).Seconds())
		if retry < 1 {
			retry = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		w.WriteHeader(http.StatusTooManyRequests)
		s.logger.Warn("refused the handshake of the stream", "address", address)
		return
	}

	caller, token, err := s.authenticate(r)
	if err != nil {
		if errors.Is(err, auth.ErrAuthenticationFailed) {
			w.Header().Set("WWW-Authenticate",
				`Bearer realm="Misskey", error="invalid_token", error_description="Failed to authenticate"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		s.logger.Error("authenticate the caller of the stream", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if caller != nil && caller.IsSuspended {
		w.WriteHeader(http.StatusForbidden)
		return
	}

	restricted := token != nil
	if restricted {
		for _, permission := range token.Permission {
			if permission == auth.PermissionReadAllNotes {
				restricted = false
				break
			}
		}
	}
	ctx = auth.WithPrivateNotesRestriction(ctx, restricted)

	// The number of the connections the server serves at once is bounded, so
	// that a flood of upgrades cannot hold more file descriptors and
	// goroutines than the instance has room for. A caller that finds no seat
	// is refused rather than made to wait, and the refusal is an answer and
	// not a closed socket: the seat is taken before the connection is
	// accepted, because the handshake of the protocol is the point of no
	// return of the route.
	key := ""
	if address != "" {
		key = ratelimit.ActorKey(address)
	}
	if !s.connections.acquire(key) {
		s.logger.Warn("a caller of the stream found no seat", "address", address)
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	defer s.connections.release(key)

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// The stream accepts the browser origin of the configured instance in
		// addition to the host of the request. The upstream backend checks no
		// origin at all; this port refuses a cross-origin handshake from a
		// page the instance does not own, because the bearer token of a
		// browser client must not be usable from another site.
		OriginPatterns: originPatternsOf(s.cfg),

		// The frames of the stream are JSON, and JSON is text that
		// repeats itself: the names of the fields of a note are the
		// same in every frame, and so are the values that most of the
		// frames hold. The compression of the frames takes the
		// bandwidth of the stream down by half or more, and the
		// bandwidth of the stream is what the instance pays for when
		// it serves many connections.
		//
		// The window of the compression is kept between the frames of
		// a connection, because the frames of a connection are the
		// frames of the same kind of notes and they repeat
		// themselves the most that way.
		CompressionMode: websocket.CompressionContextTakeover,
	})
	if err != nil {
		s.logger.Error("accept the connection of the stream", "error", err)
		return
	}
	defer conn.CloseNow()

	// The connection is counted from the moment it is accepted, because the
	// measure of the connections of the stream is read to tell an instance
	// that serves many of them from an instance that serves few, and a
	// connection that is accepted already holds a file descriptor and a
	// goroutine of the instance.
	metrics.StreamConnectionOpened()
	defer metrics.StreamConnectionClosed()

	// The number of the connections the server serves at once is bounded
	// before the handshake, so a caller that reaches this point holds a seat.

	s.logger.Info("a connection of the stream opened",
		"address", address,
		"user", callerOfConnection(caller),
	)

	conn.SetReadLimit(maxMessageSize)
	// The client sends the number of the last event it received, and the
	// instance replays the events that came after it, so that a client that
	// was away does not miss the notes that were written while it was.
	//
	// The number is read from the query of the request, and a number that
	// cannot be read is a number of zero, which is a client that knows
	// nothing and is given nothing: a client that asks for the events of
	// the instance from the beginning would be given the whole window of
	// the replay, which is not what it asked for.
	since := readSince(r)

	c := &connection{
		server:     s,
		conn:       conn,
		user:       caller,
		token:      token,
		channels:   map[string]*clientChannel{},
		watched:    map[string]int{},
		order:      []string{},
		out:        make(chan frame, maxPendingMessages),
		urgent:     make(chan frame, 1),
		latest:     map[string]frame{},
		since:      since,
		lastActive: time.Now(),
	}

	if caller != nil {
		c.viewer = newViewer(s.pool, caller, s.viewers)
		if err := c.viewer.refresh(ctx); err != nil {
			s.logger.Error("read the state of the caller", "error", err)
		}
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	go func() {
		// A panic that leaves a goroutine ends the whole process, and the
		// events of the stream carry what the other instances sent, so the
		// panic of the writer must not take the instance with it.
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}

			s.logger.Error("the writer of the stream panicked",
				"panic", rec,
				"stack", string(debug.Stack()),
			)
		}()

		c.writeLoop(ctx)
	}()

	c.logClose(c.readLoop(ctx))
}

// addressOf returns the address of the caller of a request.
func (s *Server) addressOf(r *http.Request) string {
	if s.clientAddress != nil {
		if address := s.clientAddress(r); address != "" {
			return address
		}
	}
	return r.RemoteAddr
}

// checkHandshake counts the handshake of an address.
//
// A request without an address, or an instance without a limiter, is not
// limited: the first is a request the network did not name a caller for, and
// the second is a build that runs without the services of the instance.
func (s *Server) checkHandshake(address string) ratelimit.Decision {
	allowed := ratelimit.Decision{Allowed: true}
	if address == "" || s.deps == nil || s.deps.Limiter == nil {
		return allowed
	}
	return s.deps.Limiter.Check(
		"stream:handshake:"+ratelimit.ActorKey(address),
		handshakeWindow,
		handshakeLimit,
	)
}

// authenticate resolves the caller of a connection.
//
// The token may come from the header of the request or from the query string,
// the way the upstream backend accepts it.
func (s *Server) authenticate(r *http.Request) (*sqlc.User, *sqlc.AccessToken, error) {
	token := ""
	if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") {
		token = strings.TrimPrefix(header, "Bearer ")
	}
	if token == "" {
		token = r.URL.Query().Get("i")
	}
	if token == "" {
		return nil, nil, nil
	}

	caller, accessToken, err := auth.New(s.deps.Queries).Authenticate(r.Context(), token)
	if err != nil {
		return nil, nil, err
	}

	// The upstream backend only lets an application that may read the
	// accounts use the stream.
	if accessToken != nil && !hasPermission(accessToken.Permission, "read:account") {
		return nil, nil, auth.ErrAuthenticationFailed
	}

	return caller, accessToken, nil
}

// hasPermission reports whether the list of permissions holds the one.
func hasPermission(permissions []string, name string) bool {
	for _, permission := range permissions {
		if permission == name {
			return true
		}
	}
	return false
}

// callerOfConnection names the account of a connection for the log. A
// connection of a visitor of the instance names nothing.
func callerOfConnection(user *sqlc.User) string {
	if user == nil {
		return ""
	}
	return user.ID
}

// policiesOf reads the policies of the caller.
//
// The policies of a visitor are the ones of the instance, the way the upstream
// backend resolves them.
func (s *Server) policiesOf(ctx context.Context, caller *sqlc.User) (map[string]any, error) {
	service := s.deps.Users
	if caller == nil {
		return service.PoliciesOf(ctx, nil)
	}
	return service.PoliciesOf(ctx, &caller.ID)
}

// roleAvailable reports whether the timeline of the role may be watched.
//
// The rules are the ones of the upstream RoleTimelineChannel.isAvailable: the
// role has to be public and explorable.
func (s *Server) roleAvailable(ctx context.Context, roleID string) (bool, error) {
	service := s.deps.Roles

	target, err := service.FindPublic(ctx, roleID)
	if err != nil {
		return false, err
	}
	if target == nil {
		return false, nil
	}
	return target.IsExplorable, nil
}

// readSince reads the number of the last event that the client received.
//
// The number is the query of the request of the stream, and the name of it is
// the name that the client of this port sends it under. A number that cannot
// be read is a number of zero, and a number that is below zero is a number of
// zero as well: the client of this port never sends a negative number, and a
// negative number would be a number that no event has.
func readSince(r *http.Request) int64 {
	raw := strings.TrimSpace(r.URL.Query().Get("since"))
	if raw == "" {
		return 0
	}

	number, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || number < 0 {
		return 0
	}
	return number
}
