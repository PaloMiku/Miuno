/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/systemaccount"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/netguard"
)

// keyStore reads the private keys of the accounts of the instance.
//
// The upstream backend reads them with the service `UserKeypairService`, and
// it holds the key of an account in the table of the keys of the instance.
//
// Source: packages/backend/src/core/activitypub/ApRequestService.ts
type keyStore struct {
	// pool is the database of the instance.
	pool *db.Pool
}

// PrivateKey returns the private key of the account with the identifier.
func (s *keyStore) PrivateKey(ctx context.Context, userID string) (string, error) {
	if s.pool == nil {
		return "", errors.New("federation: the database of the instance is missing")
	}

	pem, err := sqlc.New(s.pool).FederationUserKeypairPrivateKeyOfUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("federation: read the key of the account: %w", err)
	}

	return pem, nil
}

// personResolver reads the accounts of the other instances out of the
// documents of them.
//
// The upstream backend reads them with the service `ApPersonService`, and it
// fetches the account of another instance when the instance of the port does
// not know it yet.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
type personResolver struct {
	// pool is the database of the instance.
	pool *db.Pool

	// cfg is the configuration of the instance.
	cfg *config.Config

	// resolver reads the documents of the federation out of the instances of
	// the other networks.
	resolver activitypub.Resolver

	// persons reads the accounts of the other instances out of the database
	// of the instance.
	persons *activitypub.PersonService
}

// ResolvePerson returns the account of the instance that the address names.
func (r *personResolver) ResolvePerson(ctx context.Context, uri string, resolver activitypub.Resolver) (*activitypub.RemoteAccount, error) {
	if resolver == nil {
		resolver = r.resolver
	}

	return r.persons.ResolvePerson(ctx, uri, resolver)
}

// resolver builds the reader of the documents of the federation.
//
// The upstream backend reads the documents of the federation with the class
// `Resolver` of the service `ApResolverService`, and it reads the documents
// of the instance of the port out of the database of it.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
func (s *Service) federationResolver() activitypub.Resolver {
	pool := s.database()

	requests := &activitypub.RequestService{
		InstanceURL: instanceURL(s.cfg),
		Keys:        &keyStore{pool: pool},
		Client:      s.federationClient(30 * time.Second),
		Logger:      activitypub.NewLogger(s.logger),
	}

	// The instance signs the documents it fetches when the setting of it says
	// so, and the account that signs them is the account of the actor of the
	// instance, the one the upstream backend signs them with.
	signs, signer := s.signsItsFetches()

	local := &activitypub.DBResolverService{
		Host:        hostOf(s.cfg),
		InstanceURL: instanceURL(s.cfg),
		Accounts:    &activitypub.SQLPersonStore{Pool: pool},
		Notes:       &activitypub.SQLNoteStore{Pool: pool, Config: s.cfg, Queue: s.backend},
		Keys:        &activitypub.SQLPublicKeyStore{Pool: pool},
		Renderer:    s.renderer,

		// The documents of the notes of the instance are built by the service
		// of the federation, which holds the queries of the files, the
		// mentions and the questions of the instance.
		LocalNotes: s,
	}

	resolver := &activitypub.ResolverService{
		Host:                 hostOf(s.cfg),
		Requests:             requests,
		Local:                local,
		Logger:               activitypub.NewLogger(s.logger),
		SignToActivityPubGet: signs,
		SystemUserID:         signer,
		AllowedHost:          s.federationAllowsHost,
	}

	local.Persons = &personResolver{
		pool:     pool,
		cfg:      s.cfg,
		resolver: resolver,
		persons: &activitypub.PersonService{
			Host:        hostOf(s.cfg),
			InstanceURL: instanceURL(s.cfg),
			Accounts:    &activitypub.SQLPersonStore{Pool: pool},
			Resolver:    resolver,
		},
	}

	return resolver
}

// personService returns the service that reads the accounts of the other
// instances and writes them into the database of the instance.
//
// The inbox of the instance reads the account that sent an activity out of the
// document of it when the instance does not hold the account yet, because the
// first activity of an account of another instance is the one the instance
// hears of it by.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func (s *Service) personService() *activitypub.PersonService {
	pool := s.database()

	return &activitypub.PersonService{
		Host:        hostOf(s.cfg),
		InstanceURL: instanceURL(s.cfg),
		Accounts:    &activitypub.SQLPersonStore{Pool: pool},
		Resolver:    s.federationResolver(),
	}
}

// noteService returns the service that writes the notes of the other
// instances.//
// The inbox writes the note of a `Create` with the service of the ActivityPub
// notes, and not with the service of the notes of the instance: the note of
// another instance is named by its own address, it keeps the visibility of the
// audience of its document, and the instance finds it again by that address.
//
// The audience is read with the service of the audience, because the
// visibility of a note of another instance is told out of the fields `to` and
// `cc` of its document, and a note whose audience was not read is held to be
// public: the followers-only notes and the direct notes of the other instances
// would be readable by every account of the instance. The service reads the
// accounts of the audience out of the database of the instance, so it shares
// the service of the persons with the resolver.
//
// The mentions are read with the service of the mentions, because the
// accounts that a note of another instance names have to be in the database
// of the instance for the note to reach them, and the audience needs them for
// a note that is only for the accounts that it names.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
func (s *Service) noteService() *activitypub.NoteService {
	pool := s.database()

	resolver := s.federationResolver()

	// The accounts of the audience and of the mentions of a note of another
	// instance are read out of the database of the instance, the way the
	// upstream backend reads them with the service `ApPersonService` that
	// the services of the audience and of the mentions share with the
	// reader of the documents.
	persons := &activitypub.PersonService{
		Host:        hostOf(s.cfg),
		InstanceURL: instanceURL(s.cfg),
		Accounts:    &activitypub.SQLPersonStore{Pool: pool},
		Resolver:    resolver,
	}

	// The files of the note of another instance are read out of the document
	// of it and written into the drive of the instance as links, the way the
	// upstream backend writes them when the instance keeps no copy of the
	// files of the other instances.
	var images *activitypub.ImageService
	if pool != nil {
		images = &activitypub.ImageService{
			Resolver: resolver,
			Files: &fileStore{
				pool: pool,
			},
		}

		// The settings of the instance name the words the instance forbids in
		// a note. The port keeps no copy of the files of the other instances,
		// so the store links to them and the settings of the remote cache do
		// not change what is written.
		var settings *meta.Meta
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if loaded, err := meta.Load(ctx, pool); err == nil {
			settings = loaded
		}

		var words []string
		if settings != nil {
			words = settings.ProhibitedWords
		}

		return &activitypub.NoteService{
			Host:            hostOf(s.cfg),
			Resolver:        resolver,
			Notes:           &activitypub.SQLNoteStore{Pool: pool, Config: s.cfg, Queue: s.backend},
			Persons:         persons,
			Audience:        &activitypub.AudienceService{Persons: persons},
			Mentions:        &activitypub.MentionService{Persons: persons},
			Images:          images,
			Questions:       &activitypub.QuestionService{Host: hostOf(s.cfg)},
			Polls:           &activitypub.SQLNoteStore{Pool: pool, Config: s.cfg, Queue: s.backend},
			Votes:           s.pollVoter(),
			MFM:             activitypub.MfmFromHTMLService{},
			ProhibitedWords: words,
			Emojis:          &activitypub.SQLNoteStore{Pool: pool, Config: s.cfg, Queue: s.backend},
		}
	}

	// The instance that holds no database writes no note of another instance,
	// so the service of the notes answers with the parts of it that keep the
	// call from going on.
	return &activitypub.NoteService{
		Host:      hostOf(s.cfg),
		Resolver:  resolver,
		Notes:     &activitypub.SQLNoteStore{Pool: pool, Config: s.cfg, Queue: s.backend},
		Persons:   persons,
		Audience:  &activitypub.AudienceService{Persons: persons},
		Mentions:  &activitypub.MentionService{Persons: persons},
		Questions: &activitypub.QuestionService{Host: hostOf(s.cfg)},
		Polls:     &activitypub.SQLNoteStore{Pool: pool, Config: s.cfg, Queue: s.backend},
		Votes:     s.pollVoter(),
		MFM:       activitypub.MfmFromHTMLService{},
		Emojis:    &activitypub.SQLNoteStore{Pool: pool, Config: s.cfg, Queue: s.backend},
	}
}

// pollVoter returns the voter of the votes of the accounts of the other
// instances.
//
// The upstream backend writes the vote with the service `PollService` of it,
// which counts the vote in the question of the note and delivers the activity
// of the vote to the account that wrote the question. The port asks the
// service of the polls of it for the same work.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts,
// packages/backend/src/core/PollService.ts
func (s *Service) pollVoter() activitypub.PollVoter {
	pool := s.database()

	return &PollVoteService{
		Votes:    s.deps.Polls,
		pool:     pool,
		accounts: s.deps.Users,
	}
}

// signsItsFetches tells whether the instance signs the documents it fetches,
// and the identifier of the account that signs them.
//
// The upstream backend signs the fetch of a document when the setting
// `signToActivityPubGet` of the instance is on, and the account that signs it
// is the account of the actor of the instance rather than the account of the
// proxy: the proxy is the account that fetches the files of the other
// instances, and an instance that reads the signature of a fetch trusts the
// account that the other side knows as the actor of the instance.
//
// An instance that does not sign its fetches answers with nothing, and the
// fetch is made without a signature.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
func (s *Service) signsItsFetches() (bool, string) {
	pool := s.database()
	if pool == nil {
		return false, ""
	}

	// The settings are one row of a table, so a second of them is a guard
	// against a database that stopped answering rather than a budget.
	settingsCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	settings, err := meta.Load(settingsCtx, pool)
	cancel()
	if err != nil || !settings.SignToActivityPubGet {
		return false, ""
	}

	// The account of the actor is made by the first call that finds it
	// missing, and making it costs a key pair of RSA and a hash of the
	// password. The key pair is generated before the transaction, so the deadline
	// of the settings cannot stop it, but it can leave it expired by the
	// time the transaction starts: every statement of it fails at once, the
	// account is rolled back, and the next fetch starts the making again.
	// An instance in that state never signs a fetch at all, and the failure
	// is silent - the fetch is sent without a signature, which the other
	// side answers with an empty document.
	accountCtx, cancel := context.WithTimeout(context.Background(), systemAccountTimeout)
	defer cancel()

	actor, err := s.deps.SystemAccounts.Fetch(accountCtx, systemaccount.KindActor)
	if err != nil || actor == nil {
		return false, ""
	}

	return true, actor.ID
}

// systemAccountTimeout is the time the making of an account of the system is
// given.
//
// It is the deadline of the call that makes the account rather than the time
// that the making takes, so it is generous on purpose: an account that the
// deadline cuts short is an account that is made again on every call, and the
// account of the actor that signs the fetches never exists.
const systemAccountTimeout = 30 * time.Second

// hostOfAddress returns the name of the host of an address, the way the
// documents of the federation name it.
//
// The name is in the lowercase and in the punycode, because the addresses of
// the other instances compare the hosts rather than the spellings of them. An
// address that cannot be read has no host, and the answer is empty.
func hostOfAddress(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return federatedinstance.ToPuny(parsed.Host)
}

// federationClient returns the client that sends the requests of the
// federation to the other instances.
//
// The upstream backend sends them with the service `HttpRequestService`, and
// the port sends them with the client of the HTTP of the standard library of
// the language.
//
// The client is made once and kept: the transport of the HTTP keeps the
// connections of the instances it spoke to, and a transport per request opened
// a connection and a handshake per request, and it never closed the idle ones.
//
// The upstream backend destroys the connection of a server of a private
// address when it opens it, and the port does the same with the guard of the
// addresses of the private networks. Without it, an account of another
// instance could name an address of the network of the machine of the port in
// the document of it, and the instance would read it.
//
// Source: packages/backend/src/core/activitypub/ApRequestService.ts
func (s *Service) federationClient(timeout time.Duration) *httpClient {
	s.clientMu.Lock()
	defer s.clientMu.Unlock()

	if s.clients == nil {
		s.clients = map[time.Duration]*httpClient{}
	}
	if client, ok := s.clients[timeout]; ok {
		return client
	}

	transport := &http.Transport{
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		ExpectContinueTimeout: time.Second,
	}

	guard := netguard.New(s.cfg.AllowedPrivateNetworks)

	// The rules are the ones of the HttpRequestService of the upstream
	// backend: the requests go through the proxy of the setting `proxy` when
	// the instance names one, and the proxy makes the connection to the other
	// instance.
	//
	// The guard of the private networks reads the address of the connection,
	// which is the address of the proxy then, so the guard is not installed
	// as the dialer beside the proxy: it would check the proxy rather than
	// the other instance. The client checks the address of every request
	// instead, so the proxy mode checks the other instance as well.
	if s.cfg.Proxy != "" {
		if proxy, err := url.Parse(s.cfg.Proxy); err == nil {
			transport.Proxy = http.ProxyURL(proxy)
		}
	}
	if transport.Proxy == nil {
		// The guard reads the address of the connection and not the one of
		// the redirect: a redirect that names a host of the network of the
		// machine would be opened by the transport of Go, which dials the
		// address of the new request with the same function, so the guard
		// sees the address that the redirect names as well.
		transport.DialContext = guard.DialContext
	}

	client := &httpClient{
		guard: guard,
		client: &http.Client{
			Timeout:   timeout,
			Transport: transport,
			// The rules are the ones of the upstream backend: a redirect is
			// followed, and a chain of them stops.
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= maxFederationRedirects {
					return http.ErrUseLastResponse
				}
				return guard.ValidateURL(req.Context(), req.URL)
			},
		},
	}
	s.clients[timeout] = client
	return client
}

// maxFederationRedirects is the number of the redirects that the client of
// the federation follows.
const maxFederationRedirects = 3

// httpClient sends the requests of the federation to the other instances.
type httpClient struct {
	// client is the client of the HTTP, with its transport and its guard.
	client *http.Client
	// guard refuses the addresses of the private networks.
	//
	// It is kept beside the client because a proxy makes the connection
	// itself, and the guard of the transport then reads the address of the
	// proxy rather than the address of the other instance.
	guard *netguard.Guard
}

// Do sends the request and returns the answer of it.
func (c *httpClient) Do(ctx context.Context, req *http.Request) (*http.Response, error) {
	if c.guard != nil {
		if err := c.guard.ValidateURL(ctx, req.URL); err != nil {
			return nil, err
		}
	}
	return c.client.Do(req.WithContext(ctx))
}
