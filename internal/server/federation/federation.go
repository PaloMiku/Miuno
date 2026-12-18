/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package federation serves the HTTP routes of the federation.
//
// The upstream backend serves the federation on three services: the
// ActivityPubServerService holds the inbox, the outbox and the documents of
// the objects of the instance, the WellKnownServerService holds the WebFinger
// and the host-meta, and the NodeinfoServerService holds the NodeInfo
// documents.
//
// The port keeps the routes in one package, because the routes of the
// federation share one rule that the upstream backend repeats on every one of
// them: the instance refuses every one of them when the setting of the
// federation of the instance is "none".
//
// Source: packages/backend/src/server/ActivityPubServerService.ts,
// packages/backend/src/server/WellKnownServerService.ts,
// packages/backend/src/server/NodeinfoServerService.ts
package federation

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// The content types of the documents of the federation.
//
// The upstream backend answers the documents of the federation with the
// content type of ActivityPub, and it answers the WebFinger with the content
// type of the JSON of a resource descriptor.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts,
// packages/backend/src/server/WellKnownServerService.ts
const (
	// ActivityJSON is the content type of the documents of the federation.
	ActivityJSON = "application/activity+json; charset=utf-8"

	// LDJSON is the content type of the documents of the federation, for the
	// callers that ask for the vocabulary of the documents of the linked
	// data.
	//
	// Source: packages/backend/src/server/ActivityPubServerService.ts
	LDJSON = `application/ld+json; profile="https://www.w3.org/ns/activitystreams"; charset=utf-8`

	// JRDJSON is the content type of the answer of the WebFinger.
	//
	// Source: packages/backend/src/server/WellKnownServerService.ts
	JRDJSON = "application/jrd+json"

	// XRDXML is the content type of the answer of the WebFinger and of the
	// host-meta, for the callers that ask for the vocabulary of the XML.
	//
	// Source: packages/backend/src/server/WellKnownServerService.ts
	XRDXML = "application/xrd+xml"
)

// The paths of the routes of the federation.
//
// The upstream backend registers the routes of the federation on the root of
// the address of the instance, and the routes of the discovery of the
// instance under the prefix of the well known names.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts,
// packages/backend/src/server/WellKnownServerService.ts,
// packages/backend/src/server/NodeinfoServerService.ts
const (
	// WebFingerPath is the path of the WebFinger of the instance.
	WebFingerPath = "/.well-known/webfinger"

	// NodeInfo20Path is the path of the NodeInfo document of the version
	// 2.0.
	NodeInfo20Path = "/nodeinfo/2.0"

	// NodeInfo21Path is the path of the NodeInfo document of the version
	// 2.1.
	NodeInfo21Path = "/nodeinfo/2.1"
)

// The name of the home page of the software of the instance.
//
// The upstream backend writes it into the NodeInfo document.
//
// Source: packages/backend/src/server/NodeinfoServerService.ts
const nodeinfoHomepage = "https://github.com/PaloMiku/Miuno"

// The limit of the size of the body of a post to an inbox.
//
// The upstream backend limits the body of a post to an inbox to 64 kilobytes,
// because the activities of the federation are small and a bigger body is a
// denial of service.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
const inboxBodyLimit = 1024 * 64

// The value of the setting of the federation that turns the federation off.
//
// The upstream backend reads it before it answers every route of the
// federation, and it answers with the status of a request that is not allowed
// when the setting is this one.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
const federationNone = "none"

// Service serves the routes of the federation.
type Service struct {
	// pool returns the database connection pool, and it returns nothing when
	// the instance holds no database yet.
	//
	// The routes of the federation are registered before the database of the
	// instance is opened, because the server of the port registers its routes
	// when it is built, and the pool of the instance is handed to it
	// afterwards.
	pool func() *db.Pool

	// cfg is the configuration of the instance.
	cfg *config.Config

	// clients holds the clients of the HTTP of the federation, one for every
	// time that a request may take, and clientMu guards it.
	//
	// The clients are made once and kept, so that the transport of the HTTP
	// reuses the connections of the instances that it spoke to.
	clients  map[time.Duration]*httpClient
	clientMu sync.Mutex

	// logger writes the notices of the backend.
	logger *slog.Logger

	// renderer builds the documents of the federation.
	renderer *activitypub.Renderer

	// nodeInfoCache holds the NodeInfo documents of the instance by version,
	// and nodeInfoMu guards it.
	//
	// The upstream backend keeps the document for ten minutes, because it
	// costs two counts of the tables of the instance and a directory of the
	// instances of the network asks for it as often as it likes.
	//
	// Source: packages/backend/src/server/NodeinfoServerService.ts
	nodeInfoCache map[string]*nodeInfoCacheEntry
	nodeInfoMu    sync.Mutex

	// inbox dispatches the activities that the instance receives.
	//
	// The upstream backend holds the service of the inbox of the instance in
	// the module of the core of it, and the port holds it in the service of
	// the federation of it, because the service of the federation of it
	// reaches into the database of the instance.
	//
	// Source: packages/backend/src/core/activitypub/ApInboxService.ts
	inbox *activitypub.InboxService

	// deliverer delivers the activities of the instance to the instances of
	// the other networks.
	//
	// The upstream backend holds the service `ApDeliverManagerService` in the
	// module of the core of it, and the port holds it in the service of the
	// federation of it, because the service of the federation of it reaches
	// into the database of the instance.
	//
	// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
	deliverer *activitypub.Deliverer

	// backend holds the jobs of the queues of the instance.
	//
	// The upstream backend keeps the jobs of the queues in the Redis of the
	// setting `redisForJobQueue`, and the routes of the inbox of the
	// instance put the activities that they receive into the queue of the
	// inbox of it.
	//
	// Source: packages/backend/src/core/QueueService.ts
	backend queue.Backend

	// workers carries out the jobs of the queues of the instance.
	//
	// The upstream backend starts the workers of all the queues of it when
	// the backend starts, and the port starts the workers of the queues of
	// the federation with it.
	//
	// Source: packages/backend/src/queue/QueueProcessorService.ts
	workers *Workers

	// deps holds the services of the instance, which the server hands over
	// after the routes are registered.
	//
	// The federation writes the notes of the other instances, so it uses
	// the services of the composition root
	// rather than building its own: a service built here is a second object,
	// and the state it keeps is the state of that call.
	deps *api.Deps

	// metadata reads the full remote instance metadata for API requests and
	// ActivityPub work.
	metadata activitypub.InstanceMetadataRefresher
}

// Options are the options of the service of the federation.
type Options struct {
	// Pool returns the database connection pool.
	//
	// A function is used instead of the pool itself, because the server of
	// the port registers its routes before the database of the instance is
	// opened.
	Pool func() *db.Pool

	// Queue holds the jobs of the queues of the instance.
	//
	// The upstream backend puts the activity of a post to the inbox of the
	// instance into the queue of the inbox of it, and the port does the
	// same when the instance holds a queue.
	//
	// Source: packages/backend/src/core/QueueService.ts
	Queue queue.Backend

	// Config is the configuration of the instance.
	Config *config.Config

	// Logger writes the notices of the backend. A nil value means the logger
	// of the process.
	Logger *slog.Logger
}

// New returns a Service that serves the routes of the federation.
func New(opts Options) *Service {
	s := &Service{
		pool:    opts.Pool,
		cfg:     opts.Config,
		logger:  opts.Logger,
		backend: opts.Queue,
	}

	if s.logger == nil {
		s.logger = slog.Default()
	}

	s.renderer = &activitypub.Renderer{
		InstanceURL: instanceURL(opts.Config),
		Host:        hostOf(opts.Config),
	}

	return s
}

// QueueBackend returns the storage of the jobs of the queues of the instance.
//
// It answers with nothing when the instance names no Redis for the queues,
// and the queues of the instance hold no job then.
//
// Source: packages/backend/src/core/QueueService.ts
func (s *Service) QueueBackend() queue.Backend {
	if s == nil {
		return nil
	}
	return s.backend
}

// SetQueue tells the service of the federation where the jobs of the queues
// of the instance are kept.
//
// The routes of the federation are registered before the queue of the
// instance is opened, because the server of the port registers its routes
// when it is built, and the queue of the instance is handed to it afterwards.
func (s *Service) SetQueue(backend queue.Backend) {
	s.backend = backend
}

// SetDeps hands the services of the instance to the federation.
//
// The routes of the federation are registered when the server is built, and
// the services of the instance are built after it, so they are told here.
func (s *Service) SetDeps(deps *api.Deps) {
	s.deps = deps
	if deps == nil {
		return
	}
	if deps.Backups != nil && s.cfg != nil {
		deps.Backups.Resolver = s.remoteUserResolver()
	}
	if deps.Pool == nil || deps.Queries == nil || deps.FederatedInstances == nil || s.cfg == nil {
		return
	}
	if s.metadata == nil {
		s.metadata = &activitypub.SQLInstanceMetadata{
			Pool:        deps.Pool,
			Queries:     deps.Queries,
			Client:      s.federationClient(deliveryTimeout),
			InstanceURL: instanceURL(s.cfg),
			Logger:      activitypub.NewLogger(s.logger),
		}
	}
	deps.FederatedInstances.WithMetadataRefresher(s.metadata)
}

// Mux is the router that the routes of the federation are registered on.
//
// The upstream backend registers the routes of the federation on the router of
// the web framework of the instance, and the port registers them on the
// router of the server of the port.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
type Mux interface {
	// HandleFunc registers a handler for the given pattern.
	HandleFunc(pattern string, handler http.HandlerFunc)
}

// Register adds the routes of the federation to the given router.
//
// The upstream backend registers the routes of the federation on the root of
// the address of the instance, and the routes of the discovery of the
// instance under the prefix of the well known names.
//
// The port registers them on the same router as the rest of the routes of the
// instance, because the framework of the upstream backend serves them on the
// same address.
//
// The routes whose paths the pages of the browser share are left out of the
// registration, because the server of the port serves them with one handler
// that asks the caller with the header `Accept` of the request.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) Register(mux Mux) {
	// The inbox of the instance and the inbox of an account of the instance
	// are the same route, and the upstream backend registers both of them.
	mux.HandleFunc("POST /inbox", s.serveInbox)
	mux.HandleFunc("POST /users/{user}/inbox", s.serveInbox)

	// The documents of the notes of the instance.
	mux.HandleFunc("GET /notes/{note}/activity", s.serveNoteActivity)

	// The documents of the accounts of the instance.
	mux.HandleFunc("GET /users/{user}/outbox", s.serveOutbox)
	mux.HandleFunc("GET /users/{user}/followers", s.serveFollowers)
	mux.HandleFunc("GET /users/{user}/following", s.serveFollowing)
	mux.HandleFunc("GET /users/{user}/collections/featured", s.serveFeatured)
	mux.HandleFunc("GET /users/{user}/publickey", s.servePublicKey)

	// The documents of the other objects of the instance.
	mux.HandleFunc("GET /emojis/{emoji}", s.serveEmoji)
	mux.HandleFunc("GET /likes/{like}", s.serveLike)
	mux.HandleFunc("GET /follows/{follower}/{followee}", s.serveFollow)
	mux.HandleFunc("GET /follows/{followRequestId}", s.serveFollowRequest)

	// The discovery of the instance.
	mux.HandleFunc("GET /.well-known/webfinger", s.serveWebFinger)
	mux.HandleFunc("GET /.well-known/host-meta", s.serveHostMeta)
	mux.HandleFunc("GET /.well-known/host-meta.json", s.serveHostMetaJSON)
	mux.HandleFunc("GET /.well-known/nodeinfo", s.serveNodeInfoLinks)

	// The clients of the network read this discovery route to send the
	// account to the page where it changes its password.
	mux.HandleFunc("GET /.well-known/change-password", s.serveChangePassword)

	// The NodeInfo documents of the instance.
	mux.HandleFunc("GET "+NodeInfo20Path, s.serveNodeInfo20)
	mux.HandleFunc("GET "+NodeInfo21Path, s.serveNodeInfo21)
}

// instanceURL returns the address of the instance.
//
// The upstream backend reads the address of the instance out of the
// configuration, and it writes it into every document of the federation.
//
// Source: packages/backend/src/config.ts
func instanceURL(cfg *config.Config) string {
	if cfg == nil {
		return ""
	}
	return strings.TrimSuffix(cfg.URL, "/")
}

// hostOf returns the name of the host of the instance.
//
// The upstream backend reads the name of the host of the instance out of the
// address of it, and it compares the host of a request with it when it
// verifies the signature of a post to an inbox.
//
// The host of the configuration of the port is the address that the instance
// listens on, and it is not the name that the other instances know it by, so
// the name is read out of the address of the instance.
//
// The name holds the port of it when the address of the instance holds one,
// the way the upstream backend holds it.
//
// Source: packages/backend/src/config.ts
func hostOf(cfg *config.Config) string {
	if cfg == nil {
		return ""
	}

	if cfg.URL != "" {
		if parsed, err := url.Parse(cfg.URL); err == nil && parsed.Host != "" {
			return parsed.Host
		}
	}

	return cfg.Host
}

// database returns the database connection pool of the instance.
//
// It returns nil when the instance holds no database yet.
func (s *Service) database() *db.Pool {
	if s.pool == nil {
		return nil
	}
	return s.pool()
}

// queries returns the compiled queries of the database of the instance.
//
// It builds them from the pool on every call, because the routes of the
// federation are registered before the pool of the instance is opened and the
// queries have to follow the pool the instance holds now.
func (s *Service) queries() *sqlc.Queries {
	pool := s.database()
	if pool == nil {
		return nil
	}
	return sqlc.New(pool)
}

// allowed reports whether the instance serves the routes of the federation.
//
// The upstream backend reads the setting of the federation of the instance
// before it answers every route of the federation, and it answers with the
// status of a request that is not allowed when the setting is "none".
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) allowed(ctx context.Context) (bool, error) {
	pool := s.database()
	if pool == nil {
		return false, nil
	}

	settings, err := meta.Load(ctx, pool)
	if err != nil {
		return false, err
	}

	return settings.Federation != federationNone, nil
}

// refuseWhenFederationIsOff answers with the status of a request that is not
// allowed when the instance does not federate.
//
// The upstream backend answers with the status of a request that is not
// allowed and with no body at all, so that the caller of the other instance
// learns nothing about the instance.
//
// The upstream backend adds the headers of the cross origin requests to every
// route of the federation before it answers it, so they are added here as
// well, and the answer of the refusal carries them too.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) refuseWhenFederationIsOff(w http.ResponseWriter, r *http.Request) bool {
	s.writeCORS(w)

	allowed, err := s.allowed(r.Context())
	if err != nil {
		s.logger.Error("read the settings of the instance", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return true
	}

	if !allowed {
		w.WriteHeader(http.StatusForbidden)
		return true
	}

	return false
}

// writeDocument answers with a document of the federation.
//
// The upstream backend writes the contexts of the federation into the front
// of every document of it, and it answers with the content type of
// ActivityPub.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) writeDocument(w http.ResponseWriter, r *http.Request, document activitypub.IObject) {
	body, err := activitypub.MarshalDocument(document)
	if err != nil {
		s.logger.Error("write the document of the federation", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.writeCORS(w)

	w.Header().Set("Content-Type", s.contentType(r))
	w.Header().Set("Cache-Control", "public, max-age=180")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(body); err != nil {
		s.logger.Error("write the document of the federation", "error", err)
	}
}

// writeCORS adds the headers of the cross origin requests to a response.
//
// The upstream backend adds them to every route of the federation, because
// the instances of the other networks read the documents of the instance from
// a browser as well.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts,
// packages/backend/src/server/WellKnownServerService.ts,
// packages/backend/src/server/NodeinfoServerService.ts
func (s *Service) writeCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Headers", "Accept")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Expose-Headers", "Vary")
}

// writeVaryAccept tells the caches that the answer of the route depends on
// the header `Accept` of the request.
//
// The upstream backend adds the header to the routes that answer with a
// document of the federation or with a WebFinger, because the answer is a
// different one when the caller asks for another vocabulary.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts,
// packages/backend/src/server/WellKnownServerService.ts
func (s *Service) writeVaryAccept(w http.ResponseWriter) {
	w.Header().Add("Vary", "Accept")
}

// contentType returns the content type of a document of the federation.
//
// The upstream backend answers with the content type of the vocabulary of the
// linked data when the caller asks for it, and with the content type of
// ActivityPub otherwise.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) contentType(r *http.Request) string {
	if acceptsLDJSON(r) {
		return LDJSON
	}
	return ActivityJSON
}

// acceptsLDJSON reports whether the caller asked for the vocabulary of the
// linked data.
//
// The upstream backend asks the caller with the header `Accept`, and it
// answers with the vocabulary of the linked data only when the caller named
// it and named nothing else.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func acceptsLDJSON(r *http.Request) bool {
	accept := r.Header.Get("Accept")
	if accept == "" {
		return false
	}

	// The upstream backend holds the two kinds of the documents of the
	// federation in the order of the preference of the instance, and the
	// caller that named both with the same mark of the preference is
	// answered with the one the instance prefers. The caller that named the
	// vocabulary of the linked data with a higher mark of the preference is
	// answered with it.
	//
	// Source: packages/backend/src/server/ActivityPubServerService.ts
	bestLinkedData := 0.0
	bestActivityStreams := 0.0
	for _, part := range strings.Split(accept, ",") {
		media := strings.TrimSpace(part)
		quality := 1.0
		if index := strings.IndexByte(media, ';'); index >= 0 {
			for _, parameter := range strings.Split(media[index+1:], ";") {
				parameter = strings.TrimSpace(parameter)
				if value, found := strings.CutPrefix(parameter, "q="); found {
					if parsed, err := strconv.ParseFloat(value, 64); err == nil {
						quality = parsed
					}
				}
			}
			media = strings.TrimSpace(media[:index])
		}

		switch {
		case strings.EqualFold(media, "application/ld+json"):
			if quality > bestLinkedData {
				bestLinkedData = quality
			}
		case strings.EqualFold(media, "application/activity+json"):
			if quality > bestActivityStreams {
				bestActivityStreams = quality
			}
		}
	}

	return bestLinkedData > bestActivityStreams
}

// writeJSON answers with a JSON document.
//
// The upstream backend answers the documents of the discovery of the instance
// with the content type of the JSON.
//
// Source: packages/backend/src/server/WellKnownServerService.ts
func (s *Service) writeJSON(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		s.logger.Error("write the document of the discovery of the instance", "error", err)
	}
}
