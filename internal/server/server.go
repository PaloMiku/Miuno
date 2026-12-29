/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package server serves the HTTP surface of the backend.
//
// The routing semantics follow the upstream Fastify server: every endpoint is
// registered for all HTTP methods, GET is only allowed when the endpoint
// declares it, parameters are the merge of the JSON body and the query
// string, and errors are returned in the upstream error envelope.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	jsonenc "github.com/segmentio/encoding/json"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/auth"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/ratelimit"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/proxy"
	"github.com/PaloMiku/miuno/internal/proxyaddr"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
	"github.com/PaloMiku/miuno/internal/server/federation"
	"github.com/PaloMiku/miuno/internal/server/web"
)

// ErrIDUnknownEndpoint is the upstream identifier of the unknown endpoint
// error.
const ErrIDUnknownEndpoint = "2ca3b769-540a-4f08-9dd5-b5a825b6d0f1"

// maxBodySize is the upstream limit for a JSON request body.
const maxBodySize = 1024 * 1024

// The limits of a request of the API.
//
// The upstream backend writes the limits of the Fastify service of it, and the
// port writes the same ones: a body is read within half a minute, an answer is
// written within the minute after it, an idle connection is kept for two
// minutes, and the headers of a request hold at most 32 KiB.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
const (
	readTimeout    = 30 * time.Second
	writeTimeout   = 60 * time.Second
	idleTimeout    = 2 * time.Minute
	maxHeaderBytes = 32 << 10
)

// Middleware wraps an HTTP handler.
type Middleware func(http.Handler) http.Handler

// Server serves the API.
type Server struct {
	mux         *http.ServeMux
	nativeMux   *http.ServeMux
	cfg         *config.Config
	logger      *slog.Logger
	middlewares []Middleware
	registered  map[string]api.Spec
	// registry holds the endpoints and the components of the description of
	// the API.
	registry     *api.Registry
	apiDoc       apiDocument
	nativeAPIDoc apiDocument
	deps         *api.Deps
	// authenticator resolves the token of the requests that carry it in the
	// body of the request.
	authenticator Authenticator
	// raw holds the routes that are not endpoints.
	//
	// The stream answers with its own protocol, so it does not go through
	// the middlewares of the API: it gets the chain of its own, which the
	// start up names with UseRaw.
	raw map[string]http.Handler
	// rawMiddlewares wraps the routes of raw.
	//
	// The chain holds the middlewares that a route of its own protocol may
	// carry without reading the request as an endpoint: the recovery of a
	// panic, the access log and the headers of the cross origin requests.
	// The authentication of the API is not one of them, because a stream
	// names its token in the query string as well as in the header and
	// authenticates itself.
	rawMiddlewares []Middleware
	// prefixes holds the routes whose path begins with a prefix.
	//
	// The framework of the port names the parts of the paths of the routes
	// with braces, and it accepts a brace only where a whole part of the
	// path lies, so a route whose path holds a part of a name cannot be
	// named with it.
	prefixes []prefixRoute
	// proxy reads the pictures of the web.
	proxy *proxy.Service
	// federation serves the routes of the federation.
	//
	// The routes of the federation are registered when the server is built,
	// and the pool of the instance is handed to the server afterwards, so
	// the service of the federation is kept here for the workers of the
	// queues.
	federation *federation.Service
	// endpointLimiter counts the calls of every actor to every endpoint.
	//
	// The upstream backend keeps the counters in Redis, so that the limits
	// hold across several instances. This build keeps them in the process
	// when the instance names no Redis, and in the Redis of the instance
	// when it names one, so that the limit of an actor is the limit of the
	// instance and not the limit of the process that happens to serve him.
	endpointLimiter *ratelimit.Limiter
	// localLimiter is the process fallback of the endpoint limiter when the
	// instance counts in Redis.
	localLimiter *ratelimit.Limiter
	// uploadSlots holds the uploads that are being read.
	//
	// A request that carries a file holds a slot while its body is read, so
	// that a flood of uploads cannot ask the instance for more temporary
	// files and memory than the instance has room for.
	uploadSlots chan struct{}
	// fileReadSlots bounds streams open to storage backends at once.
	fileReadSlots chan struct{}
	// pages serves the pages of the browser.
	//
	// The upstream backend serves the pages of the browser on the same
	// address as the rest of the routes of the instance, and the port does
	// the same.
	pages *web.Service
	// proxies is the set of the proxies the address of a caller is read
	// through.
	//
	// The upstream backend serves the instance behind a proxy and reads the
	// address of a caller with the setting `trustProxy` of Fastify, which is
	// what the rate limit of the instance and the history of the addresses
	// of an account are counted by.
	proxies proxyaddr.Trust
	// captchaGateFallback signs the open-screen captcha gate when the active
	// provider keeps no secret of its own (the built-in Cap service).
	captchaGateFallback []byte
	// runtimeProbe holds the state of the run of the instance that the
	// readiness of it reads: the mode it runs in, and the background
	// components that are not well. The start up of the instance hands it
	// in, and an instance that holds none answers the probes the way it
	// always has.
	runtimeProbe *RuntimeProbe
}

// RuntimeProbe is the state of the run of the instance that the readiness of
// it reads.
//
// The start up of the instance holds the registry of the background
// components and the mode it resolved, and the probes of the instance are
// the surface of that state, so "the process is up" and "the instance can
// carry the traffic" are read from two different probes.
type RuntimeProbe struct {
	// Mode is the name of the mode the instance runs in.
	Mode string
	// NotReady names the background components that keep the instance from
	// serving the traffic. It answers with nothing when they are all well.
	NotReady func() []string
	// QueueRedisRequired says whether the Redis of the queues is a
	// dependency the instance cannot serve the traffic without.
	QueueRedisRequired bool
	// Restricted is the sentence the liveness of the instance reads beside
	// its OK, so an instance of a limited mode does not pass for a full one.
	Restricted string
}

// SetRuntimeProbe hands the state of the run of the instance to the probes.
func (s *Server) SetRuntimeProbe(probe *RuntimeProbe) {
	s.runtimeProbe = probe
}

// prefixRoute is a route whose path begins with a prefix.
type prefixRoute struct {
	// Prefix is the text that the path of the route begins with.
	Prefix string

	// Handler serves the paths that begin with the prefix.
	Handler http.Handler
}

// New returns a Server for the given configuration.
func New(cfg *config.Config) *Server {
	s := &Server{
		mux:        http.NewServeMux(),
		nativeMux:  http.NewServeMux(),
		cfg:        cfg,
		logger:     slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})),
		registered: map[string]api.Spec{},
		raw:        map[string]http.Handler{},
		// The limiter of the endpoints counts in the process until the
		// dependencies of the instance are known, and the Redis of them is
		// then asked whether it may count there (see `SetDeps`).
		endpointLimiter: ratelimit.NewLimiter(),
		localLimiter:    ratelimit.NewLimiter(),
		uploadSlots:     make(chan struct{}, maxConcurrentUploads),
		fileReadSlots:   make(chan struct{}, maxConcurrentFileReads),
		proxy: proxy.NewService(proxy.Options{
			UserAgent:              proxyUserAgent(cfg),
			Proxy:                  cfg.Proxy,
			AllowedPrivateNetworks: cfg.AllowedPrivateNetworks,
			MaxFileSize:            cfg.MaxFileSize,
		}),
		captchaGateFallback: captchaGateFallbackKey(),
	}
	s.pages = web.New(web.Options{
		Pool:   s.pool,
		Config: cfg,
		Logger: s.logger,
	})
	s.proxies = proxiesOf(cfg, s.logger)
	s.routes()
	return s
}

// proxiesOf reads the set of the proxies the instance believes.
//
// A setting the port cannot read is the setting of an instance that believes
// no proxy, which counts the limit of an address of the header of a caller as
// the limit of the proxy that wrote it: the wrong limit of a deployment is a
// limit that is too strict, and the wrong reading of a header is a limit that
// every caller of a proxy shares.
func proxiesOf(cfg *config.Config, logger *slog.Logger) proxyaddr.Trust {
	if cfg == nil {
		return proxyaddr.Default()
	}

	trust, err := proxyaddr.Parse(cfg.TrustProxy)
	if err != nil {
		logger.Error("the setting of the proxies is not read, and the instance believes no proxy", "error", err)
		return proxyaddr.Trust{}
	}
	return trust
}

// proxyUserAgent returns the agent the instance sends to the servers of the
// pictures of the web.
//
// The rules are the ones of the upstream backend, which sends the agent of the
// instance to the servers of the web.
func proxyUserAgent(cfg *config.Config) string {
	if cfg == nil || cfg.URL == "" {
		return "Miuno"
	}
	return fmt.Sprintf("Miuno (%s)", cfg.URL)
}

// queueBackend returns the storage of the jobs of the queues of the instance.
//
// The upstream backend keeps the jobs of the queues in the Redis of the
// setting `redisForJobQueue`, and the routes of the inbox of the instance
// put the activities that they receive into the queue of the inbox of it.
//
// It answers with nothing when the instance names no Redis for the queues,
// and the queues of the instance hold no job then.
//
// Source: packages/backend/src/core/QueueService.ts
func (s *Server) queueBackend() queue.Backend {
	if s.deps == nil {
		return nil
	}
	return s.deps.Queue
}

// Federation returns the service that serves the routes of the federation.
//
// The workers of the queues of the instance need the service of the inbox of
// the instance, and the service of the federation holds it.
func (s *Server) Federation() *federation.Service { return s.federation }

// SetLogger replaces the logger of the server.
//
// The logger of the server is replaced after the server is built, and the
// services of the server are built with it, so they are told of it here.
func (s *Server) SetLogger(l *slog.Logger) {
	s.logger = l
	if s.pages != nil {
		s.pages.SetLogger(l)
	}
}

// SetDeps hands the services of the backend to the endpoints.
//
// The routes of the federation are registered when the server is built, and
// the pool of the instance and the queue of the instance are handed to the
// server afterwards, so the service of the federation is told of them here.
func (s *Server) SetDeps(deps *api.Deps) {
	s.deps = deps

	// The services of the composition root are the ones the transport reads,
	// so that a note of another instance joins the timelines of the instance
	// and the endpoints read the services the instance holds.
	if s.federation != nil {
		s.federation.SetQueue(deps.Queue)
		s.federation.SetDeps(deps)
	}
	if s.pages != nil {
		s.pages.SetDeps(deps)
	}

	// The limits of the endpoints are kept in the Redis of the instance when
	// it names one, so that they hold across the instances of the instance.
	//
	// The limiter is replaced and not emptied: the counts that the process
	// limiter holds are the counts of the hits that were made before the
	// Redis was known, and throwing them away would give every actor a
	// fresh allowance at the start up of the instance.
	//
	// A limiter that the Redis of the instance cannot be built for is a
	// limiter that counts in the process, which is the limiter that this
	// port has always used.
	if deps.Limiter != nil {
		s.endpointLimiter = deps.Limiter
	} else if limiter := ratelimit.NewRedisLimiterOfConfig(s.cfg); limiter != nil {
		s.endpointLimiter = limiter
	}
}

// pool returns the database connection pool of the instance.
//
// It returns nil when the instance holds no database yet.
func (s *Server) pool() *db.Pool {
	if s.deps == nil {
		return nil
	}
	return s.deps.Pool
}

// SetAuthenticator hands the authenticator to the server.
//
// The server needs it for the calls that carry the token in the body of the
// request, the way the upstream backend does for the calls that carry a file.
func (s *Server) SetAuthenticator(authenticator Authenticator) { s.authenticator = authenticator }

// Use appends middlewares that wrap every request.
func (s *Server) Use(mw ...Middleware) { s.middlewares = append(s.middlewares, mw...) }

// UseRaw adds middlewares to the routes that are not endpoints.
//
// The routes of raw answer with their own protocol and are served before the
// middlewares of the API, so they need a chain of their own: an instance that
// names none serves them bare, and the stream is then the one route of the
// instance that leaves no access log and answers no cross origin request.
func (s *Server) UseRaw(mw ...Middleware) { s.rawMiddlewares = append(s.rawMiddlewares, mw...) }

// Register adds an endpoint to the server.
func (s *Server) Register(spec api.Spec) {
	if spec.Handler == nil {
		panic("server: endpoint " + spec.Name + " has no handler")
	}
	if _, exists := s.registered[spec.Name]; exists {
		panic("server: endpoint " + spec.Name + " is registered twice")
	}
	s.registered[spec.Name] = spec
	s.mux.HandleFunc(api.BasePath+"/"+spec.Name, s.handleEndpoint(spec))
	if spec.Native.Method != "" {
		path := api.NativeBasePath + spec.Native.Path
		s.nativeMux.HandleFunc(spec.Native.Method+" "+path, s.endpointHandler(spec, &spec.Native))
	}
}

// RegisterAll adds every endpoint of the given registry.
func (s *Server) RegisterAll(r *api.Registry) {
	s.registry = r
	for _, spec := range r.All() {
		s.Register(spec)
	}
	// The endpoint that lists the endpoints of the instance needs to know
	// them.
	if s.deps != nil {
		s.deps.Registry = r
	}
}

// Handle adds a route that is not an endpoint.
//
// The route is served outside of the middlewares of the API, because the
// routes that answer with their own protocol, like the stream, must not be
// touched by them.
func (s *Server) Handle(path string, handler http.Handler) {
	s.raw[path] = handler
}

// HandlePrefix adds a route whose path begins with a prefix.
//
// The framework of the port names the parts of the paths of the routes with
// braces, and it accepts a brace only where a whole part of the path lies.
// A route whose path holds a part of a name, like the address of the page of
// an account, cannot be named with it, and it is served by this method
// instead.
//
// The route is served outside of the middlewares of the API, like the routes
// that Handle adds.
func (s *Server) HandlePrefix(prefix string, handler http.Handler) {
	s.prefixes = append(s.prefixes, prefixRoute{Prefix: prefix, Handler: handler})
}

// HandleFunc registers a handler for the given pattern.
//
// The pattern is the pattern of the framework of the port, and it names the
// method of the request and the path of it.
func (s *Server) HandleFunc(pattern string, handler http.HandlerFunc) {
	s.mux.HandleFunc(pattern, handler)
}

// Handler returns the HTTP handler of the server.
func (s *Server) Handler() http.Handler {
	// The routes whose path begins with a prefix are served before the router
	// of the server, because they answer with the same protocol as the rest
	// of the routes of the instance, and the middlewares of the API have to
	// see them.
	//
	// The upstream backend serves the trees of the static files with the same
	// rule.
	router := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, route := range s.prefixes {
			if strings.HasPrefix(r.URL.Path, route.Prefix) {
				route.Handler.ServeHTTP(w, r)
				return
			}
		}
		s.serveRouted(w, r)
	})

	var h http.Handler = router
	for i := len(s.middlewares) - 1; i >= 0; i-- {
		h = s.middlewares[i](h)
	}

	// The routes of raw are wrapped once, so that a route that answers with
	// its own protocol is served with the chain the start up named and not
	// bare, and the request of it is logged even after the connection of the
	// protocol is taken over.
	raw := make(map[string]http.Handler, len(s.raw))
	for path, handler := range s.raw {
		wrapped := handler
		for i := len(s.rawMiddlewares) - 1; i >= 0; i-- {
			wrapped = s.rawMiddlewares[i](wrapped)
		}
		raw[path] = wrapped
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if handler, ok := raw[r.URL.Path]; ok {
			handler.ServeHTTP(w, r)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// serveRouted serves a request with the routes of the server.
//
// The upstream backend renders the page of the browser for every path that
// no route of the instance serves, and the port does the same.
//
// The router of the framework of the port cannot hold a route that answers
// with every path, because it would take the paths of the API away from
// them, so the page of the browser is served by the handler that answers with
// the paths that the router does not know.
func (s *Server) serveRouted(w http.ResponseWriter, r *http.Request) {
	// The router of the framework of the port fills the names of the parts of
	// the path of the route that answers the request only when it serves the
	// request itself. Asking it for the handler of the request and serving it
	// by hand leaves the names of the parts of the path empty, and every
	// route that names a part of the path of it reads nothing.
	//
	// The router is asked for the pattern of the route first, so that the
	// paths that no route of the instance serves are known, and the request
	// is then given to the router itself, which fills the names of the parts
	// of the path.
	_, pattern := s.mux.Handler(r)
	if pattern == "" {
		s.serveSharedPath(w, r)
		return
	}
	s.mux.ServeHTTP(w, r)
}

// routes registers the routes that are not endpoints.
func (s *Server) routes() {
	s.mux.Handle(api.NativeBasePath+"/", s.nativeMux)
	// The built-in client clears browser caches through a versioned route; the
	// response carries Clear-Site-Data instead of an API JSON answer.
	s.nativeMux.HandleFunc(api.NativeBasePath+"/client/cache", s.serveNativeClearBrowserCache)
	// The client clears the cache of the browser before it reloads, and the
	// upstream backend answers the call outside of the endpoint registry.
	//
	// Source: packages/backend/src/server/api/ApiServerService.ts
	s.mux.HandleFunc(api.BasePath+"/clear-browser-cache", s.serveClearBrowserCache)
	// The health of the instance is the health of what it needs: a load
	// balancer that is told 200 by an instance whose database is gone sends
	// the callers to it anyway.
	//
	// The upstream backend names no such path, so the answer is the one of
	// this port and nothing of the wire depends on it: a plain text body and
	// the status 200 or 503, which the probes of the orchestrators read.
	s.mux.HandleFunc("GET /healthz", s.serveHealth)

	// The readiness of the instance tells whether it can carry the traffic:
	// the process may be alive while the dependencies it needs are not, and
	// a load balancer that reads the liveness of the instance sends the
	// callers to an instance that serves nothing.
	//
	// The upstream backend names no such path, so the answer is the one of
	// this port: a plain text body and the status 200 or 503, with the
	// reason of the failure in the body.
	s.mux.HandleFunc("GET /readyz", s.serveReadiness)

	// The OAuth authorization layer of the MCP endpoint owns its own discovery,
	// registration and token routes. They share the API middlewares so that
	// the access log and the cross origin headers cover them.
	s.mcpOAuthRoutes()

	// The exchange of a session of MiAuth is not an endpoint of the registry,
	// because the application that redeems the token has no account of the
	// instance yet.
	//
	// The route is registered on the router of the server and not with
	// `Handle`, because `Handle` serves a route outside of the middlewares of
	// the API, and this one is a call of the API like every other: it is
	// written down in the log, it answers to the browsers with the headers of
	// the cross origin, and a panic in it does not drop the connection.
	s.mux.HandleFunc("POST /api/miauth/{session}/check", s.serveMiauthCheck)

	// The routes of the federation are served from the address of the
	// instance, the way the upstream backend serves them.
	//
	// The upstream backend registers them on three services, and the port
	// registers them on one, because they share the rule that the instance
	// refuses all of them when it does not federate.
	s.federation = federation.New(federation.Options{
		Pool:   s.pool,
		Config: s.cfg,
		Logger: s.logger,
		Queue:  s.queueBackend(),
	})
	s.federation.Register(s)

	// The files of the drive are served from the address of the instance,
	// the way the upstream backend serves them.
	s.mux.HandleFunc("GET /files/{key}", s.serveFile)

	// The upstream backend sends a request for a file of the drive with a
	// path after the key of it to the address of the file itself.
	s.mux.HandleFunc("GET /files/{key}/{subpath...}", s.serveFilePath)

	// The icon of an account and the avatar of an account are served from the
	// address of the instance, the way the upstream backend serves them.
	//
	// The sign that lies before the name of the account is part of the path
	// of the upstream backend, and the port reads it out of the name of the
	// account, the way the upstream misc/acct reads it out.
	s.mux.HandleFunc("GET /identicon/{x}", s.serveIdenticon)
	s.mux.HandleFunc("GET /avatar/{acct}", s.serveAvatar)

	// The preview of a page of the web is served from the address of the
	// instance, the way the upstream backend serves it.
	s.mux.HandleFunc("GET /url", s.serveURLPreview)

	// The pictures of the outside are served from the proxy of the media of
	// the instance, the way the upstream backend serves them.
	s.mux.HandleFunc("GET /proxy/{path...}", s.serveProxy)

	// The assistant on a local instance reaches the Magpie gateway on the same
	// machine through this same-origin route when the gateway's CORS policy
	// does not allow the browser page to call it directly.
	s.mux.HandleFunc(magpieProxyPrefix+"/", s.serveMagpieProxy)

	// The manifest of the instance is served from the address of the instance,
	// the way the upstream backend serves it.
	s.mux.HandleFunc("GET /manifest.json", s.serveManifest)

	// The built-in Cap compatible challenge service serves the challenge and
	// redeem endpoints under the site key of the Cap widget.
	s.mux.HandleFunc("GET /cap/{sitekey}/challenge", s.serveCapChallenge)
	s.mux.HandleFunc("POST /cap/{sitekey}/challenge", s.serveCapChallenge)
	s.mux.HandleFunc("POST /cap/{sitekey}/redeem", s.serveCapRedeem)

	// The open-screen captcha gate asks a browser that has not opened the
	// instance for a long time to pass the captcha before the client boots.
	s.mux.HandleFunc("GET /captcha-gate/status", s.serveCaptchaGateStatus)
	s.mux.HandleFunc("POST /captcha-gate/verify", s.serveCaptchaGateVerify)

	// The description of the API and the page that reads it are served beside
	// the endpoints, the way the upstream backend serves them. They answer
	// from the registry, so they do not go through the middlewares of the API.
	s.mux.HandleFunc("GET /api.json", s.serveAPIJSON)
	s.mux.HandleFunc("GET /api-doc", s.serveAPIDoc)
	s.nativeMux.HandleFunc("GET "+api.NativeBasePath+"/openapi.json", s.serveNativeAPIJSON)
	s.mux.HandleFunc("GET /misskey-api-doc", s.serveMisskeyAPIDoc)

	// The static files of the instance are served from the address of the
	// instance, the way the upstream backend serves them.
	s.serveAssets()

	// The pages of the browser are served from the address of the instance,
	// the way the upstream backend serves them.
	s.webRoutes()

	// Keep retired Mastodon OAuth URLs out of the frontend fallback.
	for _, path := range []string{
		"/oauth/authorize",
		"/oauth/decision",
		"/oauth/token",
		"/oauth/revoke",
		"/.well-known/oauth-authorization-server",
	} {
		s.mux.HandleFunc(path, http.NotFound)
	}

	// Any unknown path under /api must answer with a JSON 404, otherwise the
	// client application would receive the HTML shell with status 200.
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if !s.allowRouteRequest(w, r, "unknown-api", publicRouteLimitMax, publicRouteLimitWindow) {
			writeError(w, NewRateLimitExceeded())
			return
		}
		writeError(w, &APIError{
			Message:        "Unknown API endpoint.",
			Code:           "UNKNOWN_API_ENDPOINT",
			ID:             ErrIDUnknownEndpoint,
			Kind:           KindClient,
			HTTPStatusCode: http.StatusNotFound,
		})
	})
}

// serveClearBrowserCache asks the browser to drop the state of the client.
//
// The headers are the ones of the upstream backend: a request of another
// method is refused, and the cache, the prefetched pages and the prerendered
// pages of the client go with the answer.
//
// Source: packages/backend/src/server/api/ApiServerService.ts
func (s *Server) serveClearBrowserCache(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	s.writeClearBrowserCache(w)
}

func (s *Server) serveNativeClearBrowserCache(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	s.writeClearBrowserCache(w)
}

func (s *Server) writeClearBrowserCache(w http.ResponseWriter) {
	w.Header().Set("Clear-Site-Data", `"cache", "prefetchCache", "prerenderCache", "executionContexts"`)
	w.WriteHeader(http.StatusNoContent)
}

// handleEndpoint serves a single API endpoint.
func (s *Server) handleEndpoint(spec api.Spec) http.HandlerFunc {
	return s.endpointHandler(spec, nil)
}

func (s *Server) endpointHandler(spec api.Spec, native *api.NativeRoute) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if native == nil && r.Method == http.MethodGet && !spec.AllowGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		// An endpoint that needs a file reads it from a multipart body, and
		// the body holds the parameters of the call.
		var (
			params       api.Params
			raw          []byte
			file         *api.File
			err          error
			limitChecked bool
		)

		if spec.RequireFile {
			if native != nil && r.URL.RawQuery != "" {
				writeError(w, apierr.NewInvalidParamWithReason("send upload parameters as multipart fields"))
				return
			}
			// Reading the body is the costly part of the call, and the body
			// is what names the caller of a request that carries no
			// credential in its header. A caller that the header names is
			// therefore held to the limit of the endpoint before the body is
			// read; a caller that the body names is held to it once the body
			// has been read, because the address of a request is not the
			// actor its body will name.
			if headerUser := UserFromContext(r.Context()); headerUser != nil {
				if err := s.checkLimit(r.Context(), w, spec, &api.Request{
					User:       headerUser,
					RemoteAddr: s.clientAddress(r),
					RequestID:  RequestID(r.Context()),
				}); err != nil {
					writeError(w, err)
					return
				}
				limitChecked = true
			}

			// The number of the uploads that are read at once is bounded, so
			// that a flood of requests cannot fill the disk with temporary
			// files faster than the instance reads them.
			release, ok := s.acquireUpload()
			if !ok {
				writeError(w, NewRateLimitExceeded())
				return
			}
			defer release()

			file, params, err = s.decodeMultipart(r, spec.MaxFileSize)
			if err != nil {
				if errors.Is(err, errFileTooLarge) || errors.Is(err, errRequestTooLarge) {
					// The upstream backend answers with the status of a
					// request that is too large.
					w.WriteHeader(http.StatusRequestEntityTooLarge)
					return
				}
				if errors.Is(err, errNotMultipart) {
					// The upstream backend answers with the status of a
					// client error when the request does not carry a file.
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				writeError(w, err)
				return
			}
			defer removeFile(file)
			if native != nil {
				if err := applyNativePath(r, *native, params); err != nil {
					writeError(w, err)
					return
				}
			}
		} else {
			if native != nil {
				params, raw, err = decodeNativeParams(r, *native)
			} else {
				params, raw, err = decodeParams(r)
			}
			if err != nil {
				writeError(w, err)
				return
			}
		}

		// The query string and the form of a request carry text, so the text
		// is turned into the type that the endpoint declares before the
		// endpoint reads it (the upstream backend does the same with ajv).
		api.CoerceParams(spec.Name, params)

		req := &api.Request{
			Misskey:        native == nil,
			Params:         params,
			Header:         r.Header,
			ResponseHeader: http.Header{},
			RemoteAddr:     s.clientAddress(r),
			RequestID:      RequestID(r.Context()),
			RawBody:        raw,
			File:           file,
			User:           UserFromContext(r.Context()),
			Deps:           s.deps,
		}

		// The token of a request may be in the body of it, and the header is
		// read first.
		//
		// The upstream backend reads the two in that order for every
		// endpoint rather than for the ones that carry a file, and the web
		// application of the upstream sends the token no other way: it puts
		// `i` in the body and sets no Authorization header at all. An
		// endpoint that reads only the header therefore refuses the browser
		// of its own instance, which is a state that a client of the API
		// never sees and so never reports.
		//
		// Source: packages/backend/src/server/api/ApiCallService.ts
		if native == nil && req.User == nil {
			caller, err := s.callerOfBody(r.Context(), params)
			if err != nil {
				var apiErr *APIError
				if errors.As(err, &apiErr) && apiErr.ID == apierr.ErrIDAuthentication {
					if decision := s.checkFailedAuth(r, "auth"); !decision.Allowed {
						setRetryAfter(w, decision.Reset)
						writeError(w, NewRateLimitExceeded())
						return
					}
				}
				writeError(w, err)
				return
			}
			req.User = caller
		}

		// The upstream backend remembers the address of the caller, so that the
		// administration may look it up.
		if req.User != nil {
			if err := s.recordIP(r.Context(), req.User.ID, req.RemoteAddr); err != nil {
				s.logger.Error("failed to record the address of the caller", "error", err)
			}
		}

		if !limitChecked {
			if err := s.checkLimit(r.Context(), w, spec, req); err != nil {
				s.logger.Error("the endpoint failed", "endpoint", spec.Name, "error", err)
				writeError(w, err)
				return
			}
		}

		// A secure endpoint may only be called with the native application
		// token of an account.
		//
		// The upstream backend checks this before it checks the permissions
		// of the caller, so a caller that used the token of an application
		// is refused with the access denied error.
		if spec.Secure && (req.User == nil || req.User.AccessTokenID != "") {
			s.logger.Error("the endpoint failed", "endpoint", spec.Name, "error", "the caller is not secure")
			writeError(w, NewAccessDenied())
			return
		}

		if err := checkAppPermission(spec, req.User); err != nil {
			s.logger.Error("the endpoint failed", "endpoint", spec.Name, "error", err)
			writeError(w, err)
			return
		}

		// An endpoint that needs an account may not be called by a visitor.
		//
		// The rule lives here rather than in the handlers because the
		// handlers read the caller with a helper that answers nothing for a
		// visitor, and an endpoint that declares only a credential declares
		// no privilege that the check below would catch: the declaration
		// would then be documentation of a rule that nobody enforces.
		//
		// Source: packages/backend/src/server/api/ApiCallService.ts
		if spec.RequireCredential && req.User == nil {
			s.logger.Error("the endpoint failed", "endpoint", spec.Name, "error", "the caller did not sign in")
			writeError(w, NewCredentialRequired())
			return
		}

		// The privilege that an endpoint declares is enforced here rather
		// than in the handler of the endpoint, so that an endpoint that
		// forgot to ask is not an endpoint that any account may call.
		//
		// The upstream backend asks it inside the handler of every
		// moderated endpoint, which is why its `requireModerator` is
		// repeated 90 times over and why a new endpoint may miss it.
		if err := s.checkPrivilege(r.Context(), spec, req); err != nil {
			s.logger.Error("the endpoint failed", "endpoint", spec.Name, "error", err)
			writeError(w, err)
			return
		}

		// Aria sends editId instead of noteId. Keep the shared validator
		// and the native path parameter rules unchanged.
		if req.Misskey && spec.Name == "notes/edit" && params.Has("editId") {
			id, ok := params.String("editId")
			if !ok || (params.Has("noteId") && params["noteId"] != id) {
				writeError(w, apierr.NewInvalidParamWithReason("editId must be a string matching noteId when both are supplied"))
				return
			}
			params["noteId"] = id
		}

		// The request is held to the rules of the schema of the endpoint
		// before the endpoint runs, the way the upstream backend holds it
		// with ajv: a request that leaves out a parameter that the schema
		// requires, or that gives a parameter a value the schema refuses,
		// never reaches the handler of the endpoint.
		//
		// The check of the privilege comes first, because the upstream
		// backend asks the privilege inside the handler of the endpoint and
		// reads the parameters of the request after that: an endpoint whose
		// policy is closed for the caller answers with the refusal of the
		// policy and not with the refusal of the parameters of it.
		if err := api.ValidateParams(spec.Name, params); err != nil {
			writeError(w, apierr.NewInvalidParamWithReason(err.Error()))
			return
		}

		// An account that moved to another account may not call an endpoint
		// that refuses it.
		//
		// The upstream backend checks this after it checks the credential of
		// the caller, so a caller that did not sign in receives the missing
		// credential error of the endpoint instead.
		if spec.ProhibitMoved && req.User != nil {
			moved, err := s.movedTo(r.Context(), req.User.ID)
			if err != nil {
				s.logger.Error("failed to read the account of the caller", "error", err)
				writeError(w, NewInternalError())
				return
			}
			if moved != nil {
				s.logger.Error("the endpoint failed", "endpoint", spec.Name, "error", "the account moved")
				writeError(w, NewAccountMoved())
				return
			}
		}

		if native != nil && req.User != nil && native.Method == http.MethodGet {
			w.Header().Set("Cache-Control", "private, no-store")
		}

		handlerCtx := r.Context()
		if req.User != nil {
			handlerCtx = WithUser(handlerCtx, req.User)
		}
		result, err := spec.Handler(handlerCtx, req)

		for key, values := range req.ResponseHeader {
			for i, value := range values {
				// The first value replaces the header, so that an
				// endpoint can override a header the middlewares
				// set. The upstream backend does the same.
				if i == 0 {
					w.Header().Set(key, value)
					continue
				}
				w.Header().Add(key, value)
			}
		}

		if err != nil {
			s.logger.Error("the endpoint failed", "endpoint", spec.Name, "error", err)
			writeError(w, err)
			return
		}

		// The upstream backend lets a client that did not sign in keep the
		// answer of an endpoint that names a time to keep it.
		//
		// The header is written after the handler ran, so that an endpoint
		// whose answer depends on the caller may refuse to have it kept by a
		// shared cache.
		//
		// The upstream backend writes it only for an answer that succeeded,
		// and so does the port.
		if spec.CacheSec > 0 && r.Method == http.MethodGet &&
			req.User == nil && req.Header.Get("Authorization") == "" &&
			req.Params["i"] == nil &&
			w.Header().Get("Cache-Control") == "" {
			w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", spec.CacheSec))

			// The answer of an endpoint may depend on who asked, and a cache
			// keeps one answer for an address, so the cache is told that the
			// answer varies with the credential of the request. Without it, a
			// cache that holds the answer of a visitor hands it to a caller
			// that signed in as well.
			w.Header().Add("Vary", "Authorization")
		}

		if result == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := jsonenc.NewEncoder(w).Encode(result); err != nil {
			s.logger.Error("failed to encode response", "endpoint", spec.Name, "error", err)
		}
	}
}

// clientAddress returns the address of the caller of a request.
//
// The upstream backend reads the address with the setting `trustProxy` of
// Fastify: a request that went through the proxies of the instance holds the
// address of the caller in the header they wrote, and a request from anywhere
// else holds the address of the connection. The limits of the instance and the
// history of the addresses of an account are counted by the answer, so the two
// of them see the caller rather than the proxy in front of it.
//
// Source: packages/backend/src/server/ServerService.ts
func (s *Server) clientAddress(r *http.Request) string {
	header := "X-Forwarded-For"
	if pool := s.pool(); pool != nil {
		if instance, err := meta.Load(r.Context(), pool); err == nil && instance.IPLoggingHeader != nil {
			if name := strings.TrimSpace(*instance.IPLoggingHeader); name != "" {
				header = name
			}
		}
	}
	return s.proxies.Client(r.RemoteAddr, r.Header.Get(header))
}

// ClientAddress returns the address of the caller of a request, with the
// chain of the proxies the instance believes.
//
// The routes that are not endpoints are served before the handler of the API
// and read the address themselves, so the reading of it is exported for them:
// a limit that counted the address of the proxy would be one limit for every
// caller behind it.
func (s *Server) ClientAddress(r *http.Request) string { return s.clientAddress(r) }

// TrustsEveryProxy reports whether the configuration believes every proxy.
//
// The start up warns when it does, because a client that is not behind a
// proxy names its own address in the header of the forwarding then.
func (s *Server) TrustsEveryProxy() bool { return s.proxies.TrustsEveryProxy() }

// recordIP writes the address of a caller into the history of the addresses of
// its account.
//
// The rules are the ones of the upstream ApiCallService.logIp: the address of
// the caller is kept without the port of it.
func (s *Server) recordIP(ctx context.Context, userID, remoteAddr string) error {
	if s.deps == nil || s.deps.Pool == nil {
		return nil
	}

	address := remoteAddr
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		address = host
	}

	return s.deps.Users.RecordIP(ctx, userID, address)
}

// movedTo reads the address of the account the account of the caller moved to.
//
// It returns nil when the account did not move.
func (s *Server) movedTo(ctx context.Context, userID string) (*string, error) {
	if s.deps == nil || s.deps.Pool == nil {
		return nil, nil
	}

	return s.deps.Users.MovedTo(ctx, userID)
}

// checkAppPermission refuses an application that may not call an endpoint.
//
// The upstream backend only checks the permissions of an application, because
// a native token holds every permission. An application may call an endpoint
// when it holds the permission of the endpoint, or when the endpoint names no
// permission and needs no credential.
func checkAppPermission(spec api.Spec, caller *api.User) error {
	if caller == nil || !caller.IsApplication {
		return nil
	}

	if spec.AppPermission != "" {
		for _, permission := range caller.Permissions {
			if permission == spec.AppPermission {
				return nil
			}
		}
		return NewPermissionDenied()
	}

	// An endpoint that names no permission is still closed to an application
	// when it needs the account or a privilege: the application was granted
	// no scope that covers the endpoint, and the account behind the token is
	// not a grant of the application. The upstream backend reads the same
	// three declarations here.
	if spec.RequireCredential || spec.NeedsPrivilege() {
		return NewPermissionDenied()
	}
	return nil
}

// checkPrivilege refuses a caller that does not hold the privilege or the
// policy of the roles that the endpoint declares.
//
// The endpoints of the administration still ask for the privilege themselves,
// because they need the account they resolved; this is the second, structural
// answer, and it is the one that a new endpoint cannot forget.
//
// A caller that did not sign in is refused with the missing credential error
// before the roles are read, the way the upstream backend refuses it inside the
// handler rather than at the gate. An endpoint that declares only a policy is
// the exception: the upstream backend judges a caller that did not sign in by
// the default policies of the instance, which is what makes `users/search` open
// to a visitor that the instance allows to search.
func (s *Server) checkPrivilege(ctx context.Context, spec api.Spec, req *api.Request) error {
	if !spec.NeedsPrivilege() && !spec.NeedsPolicy() {
		return nil
	}

	if spec.NeedsPrivilege() && req.User == nil {
		return NewCredentialRequired()
	}

	var userID *string
	if req.User != nil {
		userID = &req.User.ID
	}

	privilege, err := s.privilegeOf(ctx, userID, spec.NeedsPolicy())
	if err != nil {
		s.logger.Error("read the privileges of the caller", "user", userID, "error", err)
		return NewInternalError()
	}

	switch spec.DenialOf(privilege) {
	case api.DenialAdministrator:
		return NewAdminRolePermissionDenied()
	case api.DenialPrivilege:
		return NewRequiredPrivilege()
	case api.DenialPolicy:
		return NewRolePolicyDenied()
	default:
		return nil
	}
}

// privilegeOf reads the privileges that an account holds.
//
// The administrator question is asked first, because an administrator is a
// moderator as well: the second query is skipped for the accounts that hold the
// administrator role, which are the ones that call the most endpoints of the
// administration.
//
// The policies cost a third query and are read only when the endpoint declares
// one, because an administrator passes the policy without them and because most
// endpoints declare none. A caller that did not sign in is read as no account at
// all, which answers with the default policies of the instance.
func (s *Server) privilegeOf(ctx context.Context, userID *string, withPolicies bool) (api.Privilege, error) {
	if s.deps == nil || s.deps.Pool == nil {
		return api.Privilege{}, nil
	}

	service := s.deps.Users

	if userID == nil {
		if !withPolicies {
			return api.Privilege{}, nil
		}
		policies, err := service.PoliciesOf(ctx, nil)
		if err != nil {
			return api.Privilege{}, err
		}
		return api.Privilege{Policies: policies}, nil
	}

	administrator, err := service.IsAdministrator(ctx, *userID)
	if err != nil {
		return api.Privilege{}, err
	}
	if administrator {
		// The policies of the administrator are read as well when the
		// caller of the endpoint asks for them.
		if !withPolicies {
			return api.Privilege{Moderator: true, Administrator: true}, nil
		}

		policies, err := service.PoliciesOf(ctx, userID)
		if err != nil {
			return api.Privilege{}, err
		}
		return api.Privilege{Moderator: true, Administrator: true, Policies: policies}, nil
	}

	moderator, err := service.IsModerator(ctx, *userID)
	if err != nil {
		return api.Privilege{}, err
	}

	if !withPolicies {
		return api.Privilege{Moderator: moderator}, nil
	}

	policies, err := service.PoliciesOf(ctx, userID)
	if err != nil {
		return api.Privilege{}, err
	}

	return api.Privilege{Moderator: moderator, Policies: policies}, nil
}

// checkLimit counts a call of an endpoint and refuses it when the caller has
// called it too often.
//
// The upstream backend limits the calls of an endpoint per user, and per
// address for the callers that are not signed in. The limit of a user is
// divided by the factor of its policies, so that a user that is allowed to
// do more may do more.
func (s *Server) checkLimit(ctx context.Context, w http.ResponseWriter, spec api.Spec, req *api.Request) error {
	limit := spec.Limit
	if limit == nil {
		limit = &api.Limit{Duration: defaultEndpointLimitWindow, Max: defaultEndpointLimitMax}
	}

	actor := ""
	if req.User != nil {
		actor = req.User.ID
	} else if s.cfg.IPRateLimitEnabled() {
		actor = ratelimit.ActorKey(req.RemoteAddr)
	}
	if actor == "" {
		return nil
	}

	max := limit.Max
	if req.User != nil {
		factor := s.rateLimitFactor(ctx, req.User.ID)
		if factor <= 0 {
			return nil
		}
		max = int(float64(max) / factor)
	}

	decision := s.checkRateLimit(actor+":"+spec.Name, limit.Duration, max)
	if !decision.Allowed {
		setRetryAfter(w, decision.Reset)
		return NewRateLimitExceeded()
	}
	return nil
}

// rateLimitFactor returns the factor of the limits of a user.
func (s *Server) rateLimitFactor(ctx context.Context, userID string) float64 {
	if s.deps == nil {
		return 1
	}

	service := s.deps.Users
	policies, err := service.Policies(ctx, userID)
	if err != nil {
		s.logger.Warn("read the policies of the caller", "user", userID, "error", err)
		return 1
	}

	if factor, ok := policies["rateLimitFactor"].(float64); ok {
		return factor
	}
	return 1
}

// decodeParams merges the JSON body and the query string into one parameter
// object, the way the upstream backend does.
func decodeParams(r *http.Request) (api.Params, []byte, error) {
	params := api.Params{}

	for key, values := range r.URL.Query() {
		if len(values) == 0 {
			continue
		}
		params[key] = values[0]
	}

	if r.Body == nil || r.Method == http.MethodGet || r.Method == http.MethodHead {
		return params, nil, nil
	}

	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBodySize+1))
	if err != nil {
		return nil, nil, NewInternalError()
	}
	if len(raw) > maxBodySize {
		return nil, nil, NewInvalidParam()
	}
	if len(raw) == 0 {
		return params, nil, nil
	}

	contentType := r.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "application/json") {
		// Form encoded bodies are accepted the same way the upstream backend
		// accepts them.
		if strings.HasPrefix(contentType, "application/x-www-form-urlencoded") {
			values, err := parseForm(raw)
			if err != nil {
				return nil, nil, NewInvalidParam()
			}
			for key, list := range values {
				if len(list) > 0 {
					params[key] = list[0]
				}
			}
			return params, raw, nil
		}
		return params, raw, nil
	}

	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, nil, NewInvalidParam()
	}
	for key, value := range body {
		params[key] = value
	}
	return params, raw, nil
}

// parseForm parses an application/x-www-form-urlencoded body.
func parseForm(raw []byte) (url.Values, error) {
	return url.ParseQuery(string(raw))
}

// decodeMultipart reads the parameters and the file of a request that carries
// a file.
//
// The rules are the ones of the upstream ApiCallService.handleMultipartRequest:
// the fields of the request become the parameters of the call, and the query
// string holds the rest.
func (s *Server) decodeMultipart(r *http.Request, maxFileSizeOverride int64) (*api.File, api.Params, error) {
	params := api.Params{}
	for key, values := range r.URL.Query() {
		if len(values) == 0 {
			continue
		}
		params[key] = values[0]
	}

	maxFileSize := s.maxFileSize()
	if maxFileSizeOverride > 0 {
		maxFileSize = maxFileSizeOverride
	}
	file, fields, err := parseMultipart(r, maxFileSize)
	if err != nil {
		return nil, nil, err
	}

	for key, value := range fields {
		params[key] = value
	}
	return file, params, nil
}

// maxFileSize returns the number of the bytes a file of a request may hold.
//
// The upstream backend limits the files of a request with the setting
// maxFileSize of the configuration.
func (s *Server) maxFileSize() int64 {
	if s.cfg != nil && s.cfg.MaxFileSize > 0 {
		return s.cfg.MaxFileSize
	}
	return defaultMaxFileSize
}

// acquireUpload takes one of the slots of the uploads of the instance.
//
// It answers whether a slot was free, and the caller frees the slot with the
// returned function. A request that finds no free slot is refused rather than
// made to wait, so that the uploads that fill the slots are not joined by a
// queue of requests that hold a connection while they wait.
func (s *Server) acquireUpload() (func(), bool) {
	select {
	case s.uploadSlots <- struct{}{}:
		return func() { <-s.uploadSlots }, true
	default:
		return nil, false
	}
}

// callerOfBody resolves the caller of a request that carries its token in the
// body of it.
//
// The upstream backend reads the token of a request from the header, and falls
// back to the field i of the body when the header names none. The field is the
// way the web application of the upstream signs its calls, and the way most
// clients of the API sign theirs, so an instance that reads only the header is
// an instance whose own pages cannot act.
//
// Source: packages/backend/src/server/api/ApiCallService.ts
func (s *Server) callerOfBody(ctx context.Context, params api.Params) (*api.User, error) {
	raw, present := params["i"]
	if !present || raw == nil {
		return nil, nil
	}

	// The upstream backend answers a bad request when the field is there and
	// is not a string, before it asks whether the token is a good one: the
	// field is the credential, and a credential of the wrong type is a
	// request that is malformed rather than one that is not signed in.
	token, ok := raw.(string)
	if !ok {
		return nil, &api.RawError{StatusCode: http.StatusBadRequest}
	}
	if token == "" || s.authenticator == nil {
		return nil, nil
	}

	user, accessToken, err := s.authenticator.Authenticate(ctx, token)
	if err != nil {
		if errors.Is(err, auth.ErrAuthenticationFailed) {
			return nil, NewAuthenticationFailed()
		}
		if errors.Is(err, auth.ErrAccountSuspended) {
			return nil, NewAccountSuspended()
		}
		return nil, NewInternalError()
	}

	return CallerOf(user, accessToken), nil
}

// healthCheckTimeout bounds the answer of the health of the instance.
//
// The probe is read by an orchestrator that kills the instance when the probe
// takes too long, so a dependency that hangs must fail the probe rather than
// hold it.
const healthCheckTimeout = 2 * time.Second

// serveHealth tells whether the instance reaches what it needs.
//
// The status is 200 when every dependency answers and 503 when one of them
// does not. The body names the dependency that does not, and the error of it
// is written to the log: the answer of the probe is read by an orchestrator
// and may be read by anyone who reaches the instance, and the error of a
// dependency may carry the credentials or the address of it.
func (s *Server) serveHealth(w http.ResponseWriter, r *http.Request) {
	var failures []string

	if err := s.pingDatabase(r.Context()); err != nil {
		s.logProbeFailure("postgres", err)
		failures = append(failures, "postgres: unavailable")
	}
	if err := s.pingQueueRedis(r.Context()); err != nil {
		s.logProbeFailure("redis", err)
		failures = append(failures, "redis: unavailable")
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")

	if len(failures) > 0 {
		// The answer of an instance that is not healthy must not be kept by
		// a cache of the way, the same way the answer of the stream is not.
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, strings.Join(failures, "\n")+"\n")
		return
	}

	// An instance of a limited mode says so in the body of its liveness, so
	// an operator who reads the probe reads the capabilities with it. The
	// status stays 200: the process is alive, and the liveness of the
	// process is the question this probe answers.
	if s.runtimeProbe != nil && s.runtimeProbe.Restricted != "" {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "OK ("+s.runtimeProbe.Restricted+")\n")
		return
	}

	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "OK")
}

// serveReadiness tells whether the instance can carry the traffic.
//
// The status is 200 when the dependencies the mode needs answer and the
// background components of the instance run, and 503 with the failing
// dependency named in the body when one of them does not. The error of the
// dependency is written to the log rather than to the body, for the reason
// `serveHealth` gives. A process that is alive but whose workers left is an
// instance that answers the liveness with OK and the readiness with 503,
// which is the difference the two probes exist for.
func (s *Server) serveReadiness(w http.ResponseWriter, r *http.Request) {
	var failures []string

	if err := s.pingDatabase(r.Context()); err != nil {
		s.logProbeFailure("postgres", err)
		failures = append(failures, "postgres: unavailable")
	}
	if s.runtimeProbe == nil || s.runtimeProbe.QueueRedisRequired {
		// An instance that knows its mode and runs in full cannot carry the
		// traffic without the Redis of the queues: the federation delivery
		// would fall behind in silence. An instance that holds no state of
		// its run pings the Redis when it holds one, the way it always has.
		if err := s.pingQueueRedis(r.Context()); err != nil {
			s.logProbeFailure("redis", err)
			failures = append(failures, "redis: unavailable")
		}
	}
	if err := s.pages.AssetsReady(); err != nil {
		s.logProbeFailure("frontend", err)
		failures = append(failures, "frontend: unavailable")
	}
	if s.runtimeProbe != nil && s.runtimeProbe.NotReady != nil {
		reasons := s.runtimeProbe.NotReady()
		for _, reason := range reasons {
			if s.logger != nil {
				s.logger.Error("health check failed", "dependency", "background", "reason", reason)
			}
		}
		if len(reasons) > 0 {
			failures = append(failures, "background: unavailable")
		}
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	if len(failures) > 0 {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, strings.Join(failures, "\n")+"\n")
		return
	}

	w.WriteHeader(http.StatusOK)
	body := "READY"
	if s.runtimeProbe != nil && s.runtimeProbe.Mode != "" {
		body = "READY (" + s.runtimeProbe.Mode + ")"
	}
	_, _ = io.WriteString(w, body)
}

// logProbeFailure writes the reason a dependency failed a probe to the log.
//
// The body of a probe says which dependency is unavailable and nothing more,
// because the answer of a probe may be read by anyone who reaches the
// instance, while the error of a dependency may name a DSN, an address, or a
// credential.
func (s *Server) logProbeFailure(dependency string, err error) {
	if s.logger == nil {
		return
	}
	s.logger.Error("health check failed", "dependency", dependency, "error", err)
}

// pingDatabase tells whether the database of the instance answers.
//
// An instance that holds no database yet is not unhealthy by that alone: the
// routes of the instance are registered before the pool is handed to it, and
// a probe that runs then must not fail the instance.
func (s *Server) pingDatabase(ctx context.Context) error {
	pool := s.pool()
	if pool == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, healthCheckTimeout)
	defer cancel()

	return pool.Ping(ctx)
}

// pingQueueRedis tells whether the Redis of the queues of the instance
// answers.
//
// The backend of the queues is held behind the interface of the queues, which
// answers about the jobs of them and says nothing about the Redis under it,
// so the probe asks for the connection that the backend holds. An instance
// that names no Redis runs its work in its process (see the queues in
// `internal/core/queue`), so it holds no connection to fail on.
func (s *Server) pingQueueRedis(ctx context.Context) error {
	queue := s.queueBackend()
	if queue == nil {
		return nil
	}

	pinger, ok := queue.(interface {
		Ping(ctx context.Context) error
	})
	if !ok {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, healthCheckTimeout)
	defer cancel()

	return pinger.Ping(ctx)
}

// limitPruneInterval is the time between two sweeps of the windows of the
// limiter of the endpoints.
//
// The upstream backend keeps its counters in Redis, where the key of a window
// expires by itself. The map of the process has no such clock: it holds the
// window of every actor until something drops it, so an instance that serves
// whoever asks grows a window per actor it ever saw. A sweep of a minute drops
// an expired window within a minute of its end, and the shortest window an
// endpoint declares is thirty seconds.
const limitPruneInterval = time.Minute

// pruneLimiters drops the windows of the limiter of the endpoints that are
// over, until the server stops.
//
// The sweep is kept by the server rather than by the limiter, because a limiter
// has no clock of its own beyond the one it counts with: the question of when
// to forget what is over belongs to the process that owns the limiter, which is
// the one that knows how long it runs.
func (s *Server) pruneLimiters(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.endpointLimiter.Prune()
		}
	}
}

// ListenAndServe runs the server until the context is cancelled.
func (s *Server) ListenAndServe(ctx context.Context) error {
	addr := net.JoinHostPort(s.cfg.ListenAddress(), fmt.Sprintf("%d", s.cfg.Port))

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// A request that is read or answered for longer than these is a
		// client that holds a handler and a connection of the database: the
		// server had no limit on the body and none on an idle connection, so
		// a few hundred clients that sent their body slowly, or that hung up
		// without closing, took every connection of the pool.
		ReadTimeout:    readTimeout,
		WriteTimeout:   writeTimeout,
		IdleTimeout:    idleTimeout,
		MaxHeaderBytes: maxHeaderBytes,
	}

	errCh := make(chan error, 1)
	go func() {
		s.logger.Info("listening", "addr", addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	// The limiter of the endpoints is swept for as long as the server runs: a
	// window of a limiter that counts in the process is dropped by a sweep and
	// by nothing else.
	go s.pruneLimiters(ctx, limitPruneInterval)

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		s.logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownCtx)
	}
}
