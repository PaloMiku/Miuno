/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package systemqueue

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
	"github.com/PaloMiku/miuno/internal/core/remoteuser"
	"github.com/PaloMiku/miuno/internal/core/webfinger"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/netguard"
)

// refreshRemoteUsersTimeout is the time the reading of one document of the
// federation waits for the answer of the other instance.
//
// The upstream backend waits thirty seconds for the answer of a request of
// the federation, and the walk reads the documents of the accounts with the
// same patience.
const refreshRemoteUsersTimeout = 30 * time.Second

// RefreshRemoteUsers reads the documents of the accounts of the other
// instances that are a day old again.
//
// The resolver of the accounts reads a document again only when something of
// the instance asks for the account, and an account that nothing names is
// never read again. The job reads the ones that the resolver would read on
// its next encounter on a schedule instead, so that the answers of the
// instance hold what the other instance holds now.
//
// The walk reads a batch of the accounts rather than all of them, because
// the reading of a document is a request of the web, and an instance that
// holds the accounts of ten thousand of them must not spend its morning
// asking for every one of them at once.
func RefreshRemoteUsers(ctx context.Context, pool *db.Pool, cfg *config.Config) (Result, error) {
	if pool == nil {
		return Result{}, fmt.Errorf("systemqueue: the walk of the accounts of the other instances holds no database")
	}

	// The service of the accounts of the other instances tells an account of
	// the instance from an account of another instance with the name of the
	// host of the instance, and it writes the address of the instance into
	// the accounts it reads, so both of them come out of the configuration.
	host, instanceURL := addressOfInstance(cfg)

	service := &remoteuser.Service{
		Pool:        pool,
		Host:        host,
		InstanceURL: instanceURL,
		WebFinger:   webfinger.NewClient(remoteUsersHTTPClient(cfg), allowHTTP(cfg)),
		Persons: &activitypub.PersonService{
			Host:        host,
			InstanceURL: instanceURL,
			Accounts:    &activitypub.SQLPersonStore{Pool: pool},
			Resolver:    &remoteUsersResolver{client: remoteUsersHTTPClient(cfg)},
		},
	}

	read, err := service.RefreshStale(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("systemqueue: read the accounts of the other instances again: %w", err)
	}

	result := Result{Notified: read}
	if read == 0 {
		result.Note = "no account of another instance was a day old"
	}
	return result, nil
}

// addressOfInstance returns the name of the host and the address of the
// instance.
//
// The rules are the ones of the helpers of the federation: the address of the
// configuration names both of them, and the name of the host of the
// configuration is the answer when the address holds none.
func addressOfInstance(cfg *config.Config) (host, instanceURL string) {
	if cfg == nil {
		return "", ""
	}
	if parsed, err := url.Parse(cfg.URL); err == nil && parsed.Host != "" {
		return parsed.Host, strings.TrimSuffix(cfg.URL, "/")
	}
	return cfg.Host, strings.TrimSuffix(cfg.URL, "/")
}

// remoteUsersHTTPClient returns the client that reads the documents of the
// accounts of the other instances.
//
// The guard of the addresses of the private networks keeps the walk away from
// the addresses that the other instances must not be read at, the way the
// client of the federation of the instance is kept away from them.
func remoteUsersHTTPClient(cfg *config.Config) *http.Client {
	// The walk reads the networks that the configuration allows, so that an
	// account of an instance of such a network is read again as well.
	var allowed []string
	if cfg != nil {
		allowed = cfg.AllowedPrivateNetworks
	}

	return &http.Client{
		Timeout: refreshRemoteUsersTimeout,
		Transport: &http.Transport{
			DialContext: netguard.New(allowed).DialContext,
		},
	}
}

// remoteUsersResolver reads the documents of the federation for the walk of
// the accounts of the other instances.
//
// The rules are the ones of the upstream ApResolverService
// (packages/backend/src/core/activitypub/ApResolverService.ts): a document is
// asked for with the vocabulary of ActivityPub, and a document that is bigger
// than the reading of the federation carries is refused.
type remoteUsersResolver struct {
	client *http.Client
}

// Resolve returns the document of the federation that the address names.
func (r *remoteUsersResolver) Resolve(ctx context.Context, value activitypub.APObject) (activitypub.IObject, error) {
	document, err := r.fetch(ctx, value)
	if err != nil {
		return nil, err
	}
	return document, nil
}

// ResolveCollection returns the collection of the federation that the address
// names.
func (r *remoteUsersResolver) ResolveCollection(ctx context.Context, value activitypub.APObject) (activitypub.ICollection, error) {
	document, err := r.fetch(ctx, value)
	if err != nil {
		return nil, err
	}
	if !activitypub.IsCollectionOrOrderedCollection(document) {
		return nil, fmt.Errorf("systemqueue: the document of the federation is not a collection")
	}
	return document, nil
}

// fetch reads one document of the federation.
//
// The rules are the ones of the reading of the federation of the instance: an
// address that holds a fragment is refused, because the fragment does not go
// over the network, and the document is asked for with the vocabulary of
// ActivityPub.
func (r *remoteUsersResolver) fetch(ctx context.Context, value activitypub.APObject) (activitypub.IObject, error) {
	address, ok := value.(string)
	if !ok {
		object, isObject := value.(activitypub.IObject)
		if !isObject {
			return nil, fmt.Errorf("systemqueue: the value is not a document of the federation")
		}
		return object, nil
	}

	if strings.Contains(address, "#") {
		return nil, fmt.Errorf("systemqueue: cannot read the document of the address that holds a fragment")
	}

	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Host == "" {
		return nil, fmt.Errorf("systemqueue: the address is not an address of the web")
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("systemqueue: the request of the document could not be made: %w", err)
	}
	request.Header.Set("Accept", federationAcceptHeader)
	request.Header.Set("User-Agent", appinfo.UserAgent(""))

	response, err := r.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("systemqueue: the instance did not answer: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("systemqueue: the instance answered with the status %d", response.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(response.Body, federationFetchLimit+1))
	if err != nil {
		return nil, fmt.Errorf("systemqueue: the document could not be read: %w", err)
	}
	if len(raw) > federationFetchLimit {
		return nil, fmt.Errorf("systemqueue: the document is too big")
	}

	var document activitypub.IObject
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, fmt.Errorf("systemqueue: the document is not a document of the federation: %w", err)
	}

	return document, nil
}

// The rules of the size of a document of the federation, which the reading of
// the documents of the instance holds as well: a document of the accounts is
// one of the documents of the federation, and the limit of the reading of one
// is the limit of the reading of the other.
const federationFetchLimit = 5 * 1024 * 1024

// federationAcceptHeader asks for the vocabulary of ActivityPub, the way the
// reading of the documents of the federation of the instance asks for it.
const federationAcceptHeader = "application/activity+json, " +
	"application/ld+json; profile=\"https://www.w3.org/ns/activitystreams\", " +
	"application/json"

// allowHTTP reports whether the instance reads the documents of the federation
// over the plain web as well.
func allowHTTP(cfg *config.Config) bool {
	if cfg == nil {
		return false
	}
	return cfg.FederationAllowHTTP
}
