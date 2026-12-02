/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// The reasons a document of the federation cannot be resolved.
//
// The upstream backend throws them with the identifiers of the errors of it,
// and the port throws errors with the same texts, so that a caller of the
// port and a caller of the upstream backend refuse the same documents.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
var (
	// ErrCannotResolveFragment reports that the address of a document holds
	// a fragment.
	//
	// The upstream backend refuses such an address, because the fragment is
	// not sent over the HTTP, so that the address names nothing that the
	// other instance could answer with.
	ErrCannotResolveFragment = errors.New("cannot resolve URL with fragment")

	// ErrAlreadyResolved reports that the address of a document was already
	// resolved.
	//
	// The upstream backend refuses it, because the address resolves to
	// itself, and the resolution of it would never end.
	ErrAlreadyResolved = errors.New("cannot resolve already resolved one")

	// ErrRecursionLimit reports that the resolution of a document went too
	// deep.
	ErrRecursionLimit = errors.New("hit recursion limit")

	// ErrInvalidResponse reports that the answer of the other instance is
	// not a document of the federation.
	ErrInvalidResponse = errors.New("invalid response")

	// ErrInstanceBlocked reports that the host of the address of a document
	// is not allowed to talk to the instance.
	ErrInstanceBlocked = errors.New("instance is blocked")
)

// ResolverRecursionLimit is the depth of the resolution of a document that
// the upstream backend allows.
//
// The upstream backend holds the limit in the field `recursionLimit` of the
// class `Resolver` of it, and it keeps the number of it.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
const ResolverRecursionLimit = 256

// ResolverService reads the documents of the federation out of the other
// instances.
//
// The upstream backend reads them with the class `Resolver` of the service
// `ApResolverService`, which fetches them over the HTTP(S) and reads them out
// of the database of the instance when they lie on the instance of the port.
//
// The port splits the work in two, because the upstream backend reaches into
// the database of the instance in a way that the port does not:
//
//   - the service of this file fetches the documents of the other instances;
//   - the service of the file `ap_db_resolver.go` reads the documents of the
//     instance of the port out of its database.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
type ResolverService struct {
	// Host is the name of the host of the instance of the port.
	Host string

	// Requests sends the requests of the federation to the other instances.
	Requests *RequestService

	// Local reads the documents of the federation out of the database of the
	// instance of the port.
	Local LocalResolver

	// AllowedHost tells whether the instance of the port may talk to the
	// host with the given name.
	//
	// The upstream backend tells it with the service `UtilityService`, and
	// the port asks the caller, because the rule of it is a rule of the
	// instance and not of the federation.
	AllowedHost func(host string) bool

	// SignToActivityPubGet tells whether the port signs the get of a
	// document of the federation.
	//
	// The upstream backend reads the rule out of the settings of the
	// instance, and it fetches the account of the system when the rule is
	// on, so that the get carries a signature.
	SignToActivityPubGet bool

	// SystemUserID is the identifier of the account of the system, and it is
	// the account that signs the get of a document of the federation when
	// the rule of it is on.
	SystemUserID string

	// Logger writes the notices of the federation.
	Logger *Logger
}

// LocalResolver reads the documents of the federation out of the database of
// the instance of the port.
//
// The upstream backend reads them with the service `ApDbResolverService`,
// and the class `Resolver` of the service `ApResolverService` asks it for
// them when the address of a document lies on the instance of the port.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
type LocalResolver interface {
	// ResolveLocal returns the document of the federation that the address
	// names, when the address lies on the instance of the port.
	ResolveLocal(ctx context.Context, url string) (IObject, error)
}

// Resolve returns the document of the federation that the address names.
//
// The upstream backend refuses an address that holds a fragment, and it
// refuses an address that it resolved already, because the resolution of such
// an address would never end.
//
// The upstream backend refuses an address that lies on a host that the
// instance does not federate with, and it refuses the answer of the other
// instance when it does not carry the context of ActivityStreams, because a
// document without it is not a document of the federation.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
func (s *ResolverService) Resolve(ctx context.Context, value APObject) (IObject, error) {
	return s.ResolveWithHistory(ctx, value, map[string]bool{})
}

// ResolveWithHistory returns the document of the federation that the address
// names, and it refuses the addresses that the history holds.
//
// The upstream backend keeps the addresses that it resolved in the field
// `history` of the class `Resolver` of it, and it refuses an address that is
// in it, so that the resolution of an address that points at itself ends.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
func (s *ResolverService) ResolveWithHistory(ctx context.Context, value APObject, history map[string]bool) (IObject, error) {
	object, ok := value.(map[string]any)
	if ok {
		return object, nil
	}

	address, ok := value.(string)
	if !ok {
		return nil, ErrCannotDetermineID
	}

	if strings.Contains(address, "#") {
		return nil, ErrCannotResolveFragment
	}

	if history[address] {
		return nil, ErrAlreadyResolved
	}

	if len(history) > ResolverRecursionLimit {
		return nil, ErrRecursionLimit
	}

	history[address] = true

	host, err := punyHostOf(address)
	if err != nil {
		return nil, err
	}

	if s.isSelfHost(host) {
		if s.Local == nil {
			return nil, newAPError("the reader of the documents of the instance is missing")
		}
		return s.Local.ResolveLocal(ctx, address)
	}

	if s.AllowedHost != nil && !s.AllowedHost(host) {
		return nil, ErrInstanceBlocked
	}

	fetched, err := s.fetch(ctx, address)
	if err != nil {
		return nil, err
	}

	if !hasActivityStreamsContext(fetched) {
		return nil, ErrInvalidResponse
	}

	return fetched, nil
}

// ResolveCollection returns the collection of the federation that the address
// names.
//
// The upstream backend refuses an answer that is not a collection, because
// the caller of it asked for a collection.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
func (s *ResolverService) ResolveCollection(ctx context.Context, value APObject) (ICollection, error) {
	collection, err := s.Resolve(ctx, value)
	if err != nil {
		return nil, err
	}

	if !IsCollectionOrOrderedCollection(collection) {
		kind, _ := APType(collection)
		return nil, newAPError("unrecognized collection type: %s", kind)
	}

	return collection, nil
}

// fetch reads a document of the federation out of another instance.
//
// The upstream backend signs the get of the document when the setting of the
// instance says so, and it fetches it without a signature otherwise.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
func (s *ResolverService) fetch(ctx context.Context, address string) (IObject, error) {
	if s.Requests == nil {
		return nil, newAPError("the sender of the requests of the federation is missing")
	}

	if s.SignToActivityPubGet && s.SystemUserID != "" {
		return s.Requests.SignedGet(ctx, s.SystemUserID, address)
	}

	return s.Requests.Get(ctx, address)
}

// isSelfHost reports whether the host with the given name is the host of the
// instance of the port.
//
// The upstream backend tells the addresses of the instance apart by the name
// of the host of them.
//
// Source: packages/backend/src/core/UtilityService.ts
func (s *ResolverService) isSelfHost(host string) bool {
	return host == punyHostName(s.Host)
}

// hasActivityStreamsContext reports whether a document carries the context of
// ActivityStreams.
//
// The upstream backend accepts a document when the field `@context` of it is
// the name of the context of ActivityStreams, and when the field is a list of
// names, when the list holds it.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
func hasActivityStreamsContext(document IObject) bool {
	value, found := document["@context"]
	if !found {
		return false
	}

	switch typed := value.(type) {
	case string:
		return typed == ActivityStreamsContext
	case []any:
		for _, item := range typed {
			if name, ok := item.(string); ok && name == ActivityStreamsContext {
				return true
			}
		}
		return false
	default:
		return false
	}
}

// ResolveHistory keeps the addresses that a resolution of a document went
// through.
//
// The upstream backend holds the addresses in the field `history` of the class
// `Resolver` of it, and it uses them to refuse an address that it resolved
// already.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
type ResolveHistory map[string]bool

// NewResolveHistory returns a history of the addresses of a resolution.
func NewResolveHistory() ResolveHistory {
	return ResolveHistory{}
}

// Add puts an address into the history.
func (h ResolveHistory) Add(address string) {
	h[address] = true
}

// Has reports whether the history holds an address.
func (h ResolveHistory) Has(address string) bool {
	return h[address]
}

// Len returns the number of the addresses of the history.
func (h ResolveHistory) Len() int {
	return len(h)
}

// String returns the addresses of the history, joined the way a log prints
// them.
//
// The upstream backend returns the addresses of the history as a list of
// them, and the port joins them the way a log prints them.
func (h ResolveHistory) String() string {
	addresses := make([]string, 0, len(h))
	for address := range h {
		addresses = append(addresses, address)
	}
	return fmt.Sprintf("%v", addresses)
}
