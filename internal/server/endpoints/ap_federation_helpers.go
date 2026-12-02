/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/remoteuser"
	"github.com/PaloMiku/miuno/internal/core/webfinger"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// The helpers that the endpoints of the resolution of the objects of the
// federation share.

// hostOfAddress returns the name of the host of an address.
//
// The rules are the ones of the upstream UtilityService.extractDbHost: the
// name of the host is the name of the host of the address, with the port of
// it when the address holds one.
//
// Source: packages/backend/src/core/UtilityService.ts
func hostOfAddress(address string) (string, error) {
	parsed, err := url.Parse(address)
	if err != nil {
		return "", fmt.Errorf("endpoints: read the address: %w", err)
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("endpoints: the address holds no host")
	}
	return federatedinstance.ToPuny(parsed.Host), nil
}

// findRemoteUserByURI returns the account of another instance that the
// address names.
//
// It answers with nothing when the instance holds no such account.
//
// The rules are the ones of the upstream ApDbResolverService.getUserFromApId.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func findRemoteUserByURI(ctx context.Context, req *api.Request, address string) (*sqlc.User, error) {
	account, err := req.Deps.Queries.FederationRemoteUserOfURI(ctx, &address)
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("endpoints: read the account of the other instance: %w", err)
	}
	return &account, nil
}

// findRemoteNoteByURI returns the note of another instance that the address
// names.
//
// It answers with nothing when the instance holds no such note.
//
// The rules are the ones of the upstream ApDbResolverService.getNoteFromApId.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func findRemoteNoteByURI(ctx context.Context, req *api.Request, address string) (*sqlc.Note, error) {
	found, err := req.Deps.Queries.FederationNoteOfURIRemote(ctx, &address)
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("endpoints: read the note of the other instance: %w", err)
	}
	return &found, nil
}

// packNote renders a note as the upstream backend renders it.
//
// The rules are the ones of the upstream NoteEntityService.pack: the note is
// packed in its detailed form, and it is left out when the caller may not
// read it.
//
// Source: packages/backend/src/core/entities/NoteEntityService.ts
func packNote(ctx context.Context, req *api.Request, found *sqlc.Note) (map[string]any, error) {
	service := req.Deps.Notes

	return service.Pack(ctx, found, nil, note.PackOptions{
		Detail: true,
	})
}

// resolveRemotePerson writes the account of another instance into the
// database of the instance and answers with it.
//
// The rules are the ones of the upstream ApPersonService.createPerson: the
// document of the account is checked, and the account, its profile and its
// key are written into the database of the instance.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func resolveRemotePerson(ctx context.Context, req *api.Request, address string, document activitypub.IObject) (*sqlc.User, error) {
	person := &activitypub.PersonService{
		Host:        hostOfConfig(req),
		InstanceURL: instanceURLOfConfig(req),
		Accounts:    &activitypub.SQLPersonStore{Pool: req.Deps.Pool},
	}

	read, err := person.ReadPersonDocument(ctx, document, address)
	if err != nil {
		return nil, newAPError(&federationError{
			Code:    "RESPONSE_INVALID",
			Message: "the document of the account is not valid",
			ID:      errIDAPResponseInvalid,
		})
	}

	if err := person.Accounts.InsertPerson(ctx, *read); err != nil {
		return nil, fmt.Errorf("endpoints: write the account of the other instance: %w", err)
	}

	return findRemoteUserByURI(ctx, req, address)
}

// resolveRemoteNote writes the note of another instance into the database of
// the instance and answers with it.
//
// The rules are the ones of the upstream ApNoteService.createNote.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
func resolveRemoteNote(ctx context.Context, req *api.Request, address string, document activitypub.IObject) (*sqlc.Note, error) {
	service := &activitypub.NoteService{
		Host:     hostOfConfig(req),
		Resolver: newFederationResolver(req),
		Notes:    &activitypub.SQLNoteStore{Pool: req.Deps.Pool, Config: req.Deps.Config},
	}

	actor, err := resolveActorOf(ctx, req, document)
	if err != nil {
		return nil, err
	}
	if actor == nil {
		return nil, nil
	}

	created, err := service.CreateNote(ctx, document, actor, newFederationResolver(req), nil)
	if err != nil {
		return nil, newAPError(&federationError{
			Code:    "RESPONSE_INVALID",
			Message: "the document of the note is not valid",
			ID:      errIDAPResponseInvalid,
		})
	}

	if created == nil {
		return nil, nil
	}

	return findRemoteNoteByURI(ctx, req, address)
}

// resolveActorOf reads the account that wrote the document of the federation.
//
// The rules are the ones of the upstream ApNoteService.createNote: the author
// of the note has to be known, and the instance writes the account of the
// author into the database of the instance when it does not know it yet.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
func resolveActorOf(ctx context.Context, req *api.Request, document activitypub.IObject) (*activitypub.RemoteAccount, error) {
	actorID, err := activitypub.OneAPID(document["attributedTo"])
	if err != nil || actorID == "" {
		return nil, newAPError(&federationError{
			Code:    "RESPONSE_INVALID",
			Message: "the document of the note names no author",
			ID:      errIDAPResponseInvalid,
		})
	}

	person := &activitypub.PersonService{
		Host:        hostOfConfig(req),
		InstanceURL: instanceURLOfConfig(req),
		Accounts:    &activitypub.SQLPersonStore{Pool: req.Deps.Pool},
		Resolver:    newFederationResolver(req),
	}

	account, err := person.ResolvePerson(ctx, actorID, newFederationResolver(req))
	if err != nil {
		return nil, newAPError(&federationError{
			Code:    "REQUEST_FAILED",
			Message: "the author of the note could not be read",
			ID:      errIDAPRequestFailed,
		})
	}
	return account, nil
}

// refreshRemoteUser reads the document of the account of another instance
// again and writes it into the database of the instance.
//
// The rules are the ones of the upstream ApPersonService.updatePerson.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func refreshRemoteUser(ctx context.Context, req *api.Request, address string) error {
	person := &activitypub.PersonService{
		Host:        hostOfConfig(req),
		InstanceURL: instanceURLOfConfig(req),
		Accounts:    &activitypub.SQLPersonStore{Pool: req.Deps.Pool},
		Resolver:    newFederationResolver(req),
	}

	if _, err := person.UpdatePerson(ctx, address, newFederationResolver(req), nil); err != nil {
		return newAPError(&federationError{
			Code:    "REQUEST_FAILED",
			Message: "the account could not be read again",
			ID:      errIDAPRequestFailed,
		})
	}
	return nil
}

// resolveRemoteUser returns the account of another instance with the given
// name.
//
// The upstream backend resolves the account with the service
// `RemoteUserResolveService`: it looks the account up in the database of the
// instance, and it asks the other instance for the document of the account
// when the instance does not know it yet.
//
// Source: packages/backend/src/core/RemoteUserResolveService.ts
func resolveRemoteUser(ctx context.Context, req *api.Request, username string, host *string) (*sqlc.User, error) {
	service := &remoteuser.Service{
		Pool:        req.Deps.Pool,
		Host:        hostOfConfig(req),
		InstanceURL: instanceURLOfConfig(req),
		WebFinger:   webfinger.NewClient(newFederationResolver(req).client, federationAllowHTTP(req)),
		Persons: &activitypub.PersonService{
			Host:        hostOfConfig(req),
			InstanceURL: instanceURLOfConfig(req),
			Accounts:    &activitypub.SQLPersonStore{Pool: req.Deps.Pool},
			Resolver:    newFederationResolver(req),
		},
	}

	account, err := service.Resolve(ctx, username, host)
	if err != nil {
		if errors.Is(err, remoteuser.ErrUserNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return account, nil
}

// hostOfConfig returns the name of the host of the instance of the port.
//
// The rules are the ones of the upstream config, which holds the name of the
// host of the instance in its settings.
func hostOfConfig(req *api.Request) string {
	if req.Deps == nil || req.Deps.Config == nil {
		return ""
	}
	if req.Deps.Config.URL != "" {
		if parsed, err := url.Parse(req.Deps.Config.URL); err == nil && parsed.Host != "" {
			return parsed.Host
		}
	}
	return req.Deps.Config.Host
}

// instanceURLOfConfig returns the address of the instance of the port.
//
// The rules are the ones of the upstream config, which holds the address of
// the instance in its settings.
func instanceURLOfConfig(req *api.Request) string {
	if req.Deps == nil || req.Deps.Config == nil {
		return ""
	}
	return strings.TrimSuffix(req.Deps.Config.URL, "/")
}

// isNoRows reports whether the failure says that the row is not there.
//
// The rules are the ones of the pgx runtime, which reports the row that is
// not there with its own error.
func isNoRows(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}
