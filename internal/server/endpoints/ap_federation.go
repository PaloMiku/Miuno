/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the federation.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
//
// Source: packages/backend/src/server/api/endpoints/ap/show.ts
const (
	errIDAPFederationNotAllowed = "974b799e-1a29-4889-b706-18d4dd93e266"
	errIDAPURIInvalid           = "1a5eab56-e47b-48c2-8d5e-217b897d70db"
	errIDAPRequestFailed        = "81b539cf-4f57-4b29-bc98-032c33c0792e"
	errIDAPResponseInvalid      = "70193c39-54f3-4813-82f0-70a680f7495b"
	errIDAPNoSuchObject         = "dc94d745-1262-4e63-a17d-fecaa57efc82"
)

// apGet answers with the document of the federation that the address names.
//
// The rules are the ones of the upstream ap/get endpoint: only an
// administrator may call it, and the answer is the document of the other
// instance as it is.
//
// Source: packages/backend/src/server/api/endpoints/ap/get.ts
func apGet(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireAdministrator(ctx, req); err != nil {
		return nil, err
	}

	address, err := requiredStringParam(req.Params, "uri")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(address) == "" {
		return nil, apierr.NewInvalidParam()
	}

	resolver := newFederationResolver(req)

	document, err := resolver.Resolve(ctx, address)
	if err != nil {
		return nil, newAPError(err)
	}

	return document, nil
}

// apShow answers with the account or the note that the address names.
//
// The rules are the ones of the upstream ap/show endpoint: the address has to
// name an object of the federation that the instance knows or may fetch, and
// the answer tells whether the object is an account or a note.
//
// Source: packages/backend/src/server/api/endpoints/ap/show.ts
func apShow(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireUser(ctx, req); err != nil {
		return nil, err
	}

	address, err := requiredStringParam(req.Params, "uri")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(address) == "" {
		return nil, apierr.NewInvalidParam()
	}

	object, err := fetchAny(ctx, req, address)
	if err != nil {
		return nil, err
	}
	if object == nil {
		return nil, newAPError(&federationError{
			Code:    "NO_SUCH_OBJECT",
			Message: "No such object.",
			ID:      errIDAPNoSuchObject,
		})
	}

	return object, nil
}

// fetchAny answers with the account or the note that the address names.
//
// The rules are the ones of the upstream ap/show endpoint: the instance reads
// the account or the note out of its database first, and it fetches the
// document of it from the instance of it when the instance does not know it
// yet.
//
// Source: packages/backend/src/server/api/endpoints/ap/show.ts
func fetchAny(ctx context.Context, req *api.Request, address string) (any, error) {
	host, err := hostOfAddress(address)
	if err != nil {
		return nil, newAPError(&federationError{
			Code:    "URI_INVALID",
			Message: "URI is invalid.",
			ID:      errIDAPURIInvalid,
		})
	}

	allowed, err := federationHostAllowed(ctx, req, host)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, newAPError(&federationError{
			Code:    "FEDERATION_NOT_ALLOWED",
			Message: "Federation for this host is not allowed.",
			ID:      errIDAPFederationNotAllowed,
		})
	}

	// The upstream backend reads the object out of the database of the
	// instance first, because the instance knows the objects of the other
	// instances already.
	//
	// Source: packages/backend/src/server/api/endpoints/ap/show.ts
	local, err := findLocalObject(ctx, req, address)
	if err != nil {
		return nil, err
	}
	if local != nil {
		return local, nil
	}

	// The upstream backend refuses to read a document of the instance of the
	// port that the instance does not know, because the instance of the port
	// serves the document itself.
	//
	// Source: packages/backend/src/server/api/endpoints/ap/show.ts
	if isSelfHostOf(req, host) {
		return nil, nil
	}

	resolver := newFederationResolver(req)

	document, err := resolver.Resolve(ctx, address)
	if err != nil {
		return nil, newAPError(err)
	}

	id, _ := activitypub.APID(document)
	if id == "" {
		return nil, newAPError(&federationError{
			Code:    "RESPONSE_INVALID",
			Message: "Response from remote server is invalid.",
			ID:      errIDAPResponseInvalid,
		})
	}

	// The upstream backend reads the object out of the database of the
	// instance once more, because the address the caller sent may be another
	// address of the same object.
	//
	// Source: packages/backend/src/server/api/endpoints/ap/show.ts
	if id != address {
		local, err := findLocalObject(ctx, req, id)
		if err != nil {
			return nil, err
		}
		if local != nil {
			return local, nil
		}
	}

	// The upstream backend writes the account or the note of the document
	// into the database of the instance and answers with it.
	//
	// Source: packages/backend/src/server/api/endpoints/ap/show.ts
	return packRemoteObject(ctx, req, id, document)
}

// findLocalObject answers with the account or the note that the address names
// and that the instance of the port knows already.
//
// It answers with nothing when the instance holds no such object.
//
// Source: packages/backend/src/server/api/endpoints/ap/show.ts
func findLocalObject(ctx context.Context, req *api.Request, address string) (any, error) {
	account, err := findRemoteUserByURI(ctx, req, address)
	if err != nil {
		return nil, err
	}
	if account != nil {
		packed, err := packRemoteUser(ctx, req, account, nil)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"type":   "User",
			"object": packed,
		}, nil
	}

	note, err := findRemoteNoteByURI(ctx, req, address)
	if err != nil {
		return nil, err
	}
	if note != nil {
		packed, err := packNote(ctx, req, note)
		if err != nil {
			return nil, err
		}
		if packed == nil {
			return nil, nil
		}
		return map[string]any{
			"type":   "Note",
			"object": packed,
		}, nil
	}

	return nil, nil
}

// packRemoteObject writes the account or the note of a document of the
// federation into the database of the instance and answers with it.
//
// The rules are the ones of the upstream ap/show endpoint: an account is
// written by the service of the accounts, and a note is written by the service
// of the notes.
//
// Source: packages/backend/src/server/api/endpoints/ap/show.ts
func packRemoteObject(ctx context.Context, req *api.Request, address string, document activitypub.IObject) (any, error) {
	if activitypub.IsActor(document) {
		account, err := resolveRemotePerson(ctx, req, address, document)
		if err != nil {
			return nil, err
		}
		if account == nil {
			return nil, nil
		}
		packed, err := packRemoteUser(ctx, req, account, nil)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"type":   "User",
			"object": packed,
		}, nil
	}

	if activitypub.IsPost(document) {
		note, err := resolveRemoteNote(ctx, req, address, document)
		if err != nil {
			return nil, err
		}
		if note == nil {
			return nil, nil
		}
		packed, err := packNote(ctx, req, note)
		if err != nil {
			return nil, err
		}
		if packed == nil {
			return nil, nil
		}
		return map[string]any{
			"type":   "Note",
			"object": packed,
		}, nil
	}

	return nil, nil
}

// newAPError turns the failure of the reading of a document of the federation
// into an error of the API.
//
// The upstream backend turns every failure of the resolver into the error of
// the endpoint that matches the identifier of the failure.
//
// Source: packages/backend/src/server/api/endpoints/ap/show.ts
func newAPError(err error) error {
	var failure *federationError
	if !errors.As(err, &failure) {
		return &apierr.APIError{
			Message:        "Request failed.",
			Code:           "REQUEST_FAILED",
			ID:             errIDAPRequestFailed,
			Kind:           apierr.KindClient,
			HTTPStatusCode: http.StatusBadRequest,
		}
	}

	message := failure.Message
	switch failure.Code {
	case "URI_INVALID":
		message = "URI is invalid."
	case "REQUEST_FAILED":
		message = "Request failed."
	case "RESPONSE_INVALID":
		message = "Response from remote server is invalid."
	case "FEDERATION_NOT_ALLOWED":
		message = "Federation for this host is not allowed."
	case "NO_SUCH_OBJECT":
		message = "No such object."
	}

	return &apierr.APIError{
		Message:        message,
		Code:           failure.Code,
		ID:             failure.ID,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
