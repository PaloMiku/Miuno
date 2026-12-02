/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/httpsig"
	"github.com/PaloMiku/miuno/internal/core/keypair"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/systemaccount"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/netguard"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// The rules of the reading of the documents of the federation.
//
// The upstream backend reads the documents of the federation with the service
// `ApResolverService` (packages/backend/src/core/activitypub/ApResolverService.ts),
// which the wave that ports it fills in. The port reads them here, so that
// the endpoints of the federation work without it.

// The timeout of the reading of a document of the federation.
//
// The upstream backend waits ten seconds for a document of another instance
// (packages/backend/src/core/HttpRequestService.ts).
const federationFetchTimeout = 10 * time.Second

// The limit of the size of a document of the federation.
//
// The upstream backend refuses a document that is bigger than this
// (packages/backend/src/core/HttpRequestService.ts).
const federationFetchLimit = 5 * 1024 * 1024

// The kinds of the content that the upstream backend asks for.
//
// The upstream backend asks for the vocabulary of ActivityPub first, and for
// the vocabulary of the linked data as well, and it accepts the plain JSON
// as well (packages/backend/src/core/HttpRequestService.ts).
const federationAcceptHeader = "application/activity+json, " +
	"application/ld+json; profile=\"https://www.w3.org/ns/activitystreams\", " +
	"application/json"

// federationResolver reads the documents of the federation out of the
// instances of the other networks.
//
// The rules are the ones of the upstream ApResolverService: a document is
// fetched with the vocabulary of ActivityPub, and the address of it has to
// lie on an instance that the instance federates with.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
type federationResolver struct {
	// client reads the documents of the other instances.
	client *http.Client

	// pool is the database of the instance, which holds the setting of the
	// signature of the documents and the key that signs them.
	//
	// It is empty when the caller has no database, and the reader asks the
	// other instances for the documents without a signature then, the way
	// the upstream backend does when the setting of it is off.
	pool *db.Pool

	// cfg is the configuration of the instance, which the service of the
	// accounts of the system reads the address of the instance out of.
	cfg *config.Config

	// instanceURL is the address of the instance, which names the key that
	// signs the documents it reads.
	instanceURL string

	// accounts reads the accounts of the system of the instance, which the
	// reader signs its documents with.
	accounts *systemaccount.Service
}

// newFederationResolver returns a resolver that reads the documents of the
// federation.
//
// The guard of the addresses of the private networks keeps the instance away
// from the addresses that the other instances must not be read at, the way the
// agents of the HttpRequestService of the upstream backend do.
//
// The reader signs the documents it fetches when the setting of the instance
// says so, because an instance that requires a signature answers a reader that
// carries none with the status of the unauthorized.
func newFederationResolver(req *api.Request) *federationResolver {
	var pool *db.Pool
	var cfg *config.Config
	var accounts *systemaccount.Service
	if req != nil && req.Deps != nil {
		pool = req.Deps.Pool
		cfg = req.Deps.Config
		accounts = req.Deps.SystemAccounts
	}

	// The guard reads the networks that the configuration allows, so that an
	// instance that names a network it reads - the network of a machine, the
	// one of a home - reaches the accounts that live there, the way the
	// HttpRequestService of the upstream backend does (the setting
	// `allowedPrivateNetworks`).
	var allowed []string
	if cfg != nil {
		allowed = cfg.AllowedPrivateNetworks
	}
	guard := netguard.New(allowed)

	return &federationResolver{
		accounts: accounts,
		client: &http.Client{
			Timeout: federationFetchTimeout,
			// The guarded dialer opens the connection of every address,
			// the one of the plain web as well as the one of the web over
			// TLS, so that an instance cannot be read at an address of the
			// private networks. The transport makes the handshake of TLS
			// itself, because a dialer of TLS of its own that answers with
			// a plain connection writes the request of the web over TLS as
			// plain text, and the instance of the other end refuses it.
			Transport: &http.Transport{
				DialContext: guard.DialContext,
			},
		},
		pool:        pool,
		cfg:         cfg,
		instanceURL: instanceURLOfConfig(req),
	}
}

// sign adds the signature of the instance to a request of the federation.
//
// The rules are the ones of the upstream ApRequestService: the request is
// signed with the key of the account of the actor of the instance, and the
// setting of the instance decides whether it is signed at all. A request that
// cannot be signed is sent without a signature, because an instance that does
// not sign its documents still reads the documents of the others.
//
// The account is the account of the actor rather than the account of the
// proxy, because the proxy is the account that fetches the files of the other
// instances and the other side trusts the account it knows as the actor of the
// instance.
//
// Source: packages/backend/src/core/activitypub/ApRequestService.ts
func (r *federationResolver) sign(ctx context.Context, request *http.Request) {
	if r.pool == nil || r.instanceURL == "" {
		return
	}

	settings, err := meta.Load(ctx, r.pool)
	if err != nil || !settings.SignToActivityPubGet {
		return
	}

	actor, err := r.accounts.Fetch(ctx, systemaccount.KindActor)
	if err != nil || actor == nil {
		return
	}

	pem, err := sqlc.New(r.pool).FederationUserKeypairPrivateKeyOfUser(ctx, actor.ID)
	if err != nil || pem == "" {
		return
	}

	key, err := keypair.ParsePrivateKey(pem)
	if err != nil {
		return
	}

	headers := http.Header{}
	for name, values := range request.Header {
		for _, value := range values {
			headers.Add(name, value)
		}
	}
	headers.Set("Date", time.Now().UTC().Format(http.TimeFormat))
	headers.Set("Host", request.URL.Host)

	signed, err := httpsig.Sign(http.MethodGet, request.URL.String(), headers, key, keypair.KeyID(r.instanceURL, actor.ID), httpsig.SignedHeadersGet)
	if err != nil {
		return
	}

	// The agent of the HTTP client of Go writes the header of the host
	// again, and a signature over the header that changes does not match.
	signed.Headers.Del("Host")

	for name, values := range signed.Headers {
		request.Header[name] = values
	}
}

// Resolve returns the document of the federation that the value names.
//
// The rules are the ones of the upstream ApResolverService.resolve: a value
// that is not a text is the document itself, an address that holds a fragment
// cannot be resolved, because the fragment does not go over the network, and
// the address has to lie on an instance that the instance federates with.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
func (r *federationResolver) Resolve(ctx context.Context, value activitypub.APObject) (activitypub.IObject, error) {
	address, ok := value.(string)
	if !ok {
		object, isObject := value.(activitypub.IObject)
		if !isObject {
			return nil, &federationError{
				Code:    "URI_INVALID",
				Message: "the value is not a document of the federation",
				ID:      "b94fd5b1-0e3b-4678-9df2-dad4cd515ab2",
			}
		}
		return object, nil
	}

	if strings.Contains(address, "#") {
		return nil, &federationError{
			Code:    "URI_INVALID",
			Message: "cannot resolve URL with fragment",
			ID:      "b94fd5b1-0e3b-4678-9df2-dad4cd515ab2",
		}
	}

	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, &federationError{
			Code:    "URI_INVALID",
			Message: "the address is not an address",
			ID:      "b94fd5b1-0e3b-4678-9df2-dad4cd515ab2",
		}
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, &federationError{
			Code:    "URI_INVALID",
			Message: "the address is not an address of the web",
			ID:      "b94fd5b1-0e3b-4678-9df2-dad4cd515ab2",
		}
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, &federationError{
			Code:    "REQUEST_FAILED",
			Message: "the request could not be made",
			ID:      "0dc86cf6-7cd6-4e56-b1e6-5903d62d7ea5",
		}
	}
	request.Header.Set("Accept", federationAcceptHeader)
	request.Header.Set("User-Agent", appinfo.UserAgent(""))

	// The instance signs the reading of the document when its setting says
	// so, because an instance that requires a signature answers a reader
	// that carries none with the status of the unauthorized.
	r.sign(ctx, request)

	response, err := r.client.Do(request)
	if err != nil {
		return nil, &federationError{
			Code:    "REQUEST_FAILED",
			Message: "the instance did not answer",
			ID:      "0dc86cf6-7cd6-4e56-b1e6-5903d62d7ea5",
		}
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, &federationError{
			Code:    "REQUEST_FAILED",
			Message: fmt.Sprintf("the instance answered with the status %d", response.StatusCode),
			ID:      "0dc86cf6-7cd6-4e56-b1e6-5903d62d7ea5",
		}
	}

	raw, err := io.ReadAll(io.LimitReader(response.Body, federationFetchLimit+1))
	if err != nil {
		return nil, &federationError{
			Code:    "REQUEST_FAILED",
			Message: "the document could not be read",
			ID:      "0dc86cf6-7cd6-4e56-b1e6-5903d62d7ea5",
		}
	}
	if len(raw) > federationFetchLimit {
		return nil, &federationError{
			Code:    "RESPONSE_INVALID",
			Message: "the document is too big",
			ID:      "72180409-793c-4973-868e-5a118eb5519b",
		}
	}

	var document activitypub.IObject
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, &federationError{
			Code:    "RESPONSE_INVALID",
			Message: "the document is not a document of the federation",
			ID:      "72180409-793c-4973-868e-5a118eb5519b",
		}
	}

	return document, nil
}

// ResolveCollection returns the collection of the federation that the address
// names.
//
// The rules are the ones of the upstream ApResolverService.resolveCollection.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
func (r *federationResolver) ResolveCollection(ctx context.Context, value activitypub.APObject) (activitypub.ICollection, error) {
	document, err := r.Resolve(ctx, value)
	if err != nil {
		return nil, err
	}
	if !activitypub.IsCollectionOrOrderedCollection(document) {
		return nil, &federationError{
			Code:    "RESPONSE_INVALID",
			Message: "the document is not a collection",
			ID:      "f100eccf-f347-43fb-9b45-96a0831fb635",
		}
	}
	return document, nil
}

// federationError is the failure of the reading of a document of the
// federation.
//
// The upstream backend throws the error `IdentifiableError` with the
// identifier of it, and the endpoint ap/show turns every one of them into an
// error of the API.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
type federationError struct {
	// Code is the name of the error.
	Code string
	// Message is the text of the error.
	Message string
	// ID is the identifier of the error.
	ID string
}

// Error implements the error interface.
func (e *federationError) Error() string { return e.Message }

// federationHostAllowed reports whether the instance may read the documents of
// the instance with the given host.
//
// The rules are the ones of the upstream UtilityService.isFederationAllowedHost:
// the instance of the port may always read the documents of itself, the
// instance does not federate with an instance that it blocked, and it does not
// federate with an instance that it did not name when the setting of the
// federation names the instances one by one.
//
// The rules of the settings are the ones of `meta.Meta.AllowsHost`, because the
// reader of the documents of the federation asks the same question from the
// service of the federation, and one instance may not answer it two ways.
//
// Source: packages/backend/src/core/UtilityService.ts
func federationHostAllowed(ctx context.Context, req *api.Request, host string) (bool, error) {
	if host == "" {
		return false, nil
	}

	if isSelfHostOf(req, host) {
		return true, nil
	}

	settings, err := meta.Load(ctx, req.Deps.Pool)
	if err != nil {
		return false, err
	}

	return settings.AllowsHost(host), nil
}

// isSelfHostOf reports whether the host is the host of the instance of the
// port.
//
// The rules are the ones of the upstream UtilityService.isSelfHost.
//
// Source: packages/backend/src/core/UtilityService.ts
func isSelfHostOf(req *api.Request, host string) bool {
	if req.Deps == nil || req.Deps.Config == nil {
		return false
	}
	self := req.Deps.Config.URL
	if self == "" {
		return federatedinstance.ToPuny(host) == federatedinstance.ToPuny(req.Deps.Config.Host)
	}
	parsed, err := url.Parse(self)
	if err != nil {
		return federatedinstance.ToPuny(host) == federatedinstance.ToPuny(req.Deps.Config.Host)
	}
	return federatedinstance.ToPuny(parsed.Host) == federatedinstance.ToPuny(host)
}

// federationAllowHTTP reports whether the instance reads the documents of the
// federation over the plain web as well.
func federationAllowHTTP(req *api.Request) bool {
	if req == nil || req.Deps == nil || req.Deps.Config == nil {
		return false
	}
	return req.Deps.Config.FederationAllowHTTP
}
