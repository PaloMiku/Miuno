/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"net/http"
	"slices"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/sw"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The errors of the endpoints of the service worker.
//
// The identifiers are the ones of the upstream backend, so that a client of the
// upstream backend reacts the same way to this backend.
const (
	errIDSwInvalidEndpoint = "4432adbe-17c0-4f9f-b43c-9ceb2f8910fe"
	// errIDSwNoSuchRegistration holds the identifier of the upstream backend,
	// which begins with a space.
	errIDSwNoSuchRegistration = " b09d8066-8064-5613-efb6-0e963b21d012"
	// errIDSwReadNotificationsPermissionRequired is the identifier of the
	// error for an access token that cannot read notifications.
	errIDSwReadNotificationsPermissionRequired = "5ca35223-1863-4408-9cb0-40f79ab213c2"
)

// swRegister registers the account for the notifications of the browser.
//
// The rules are the ones of the upstream sw/register endpoint.
func swRegister(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	var tokenID string
	if req.User != nil {
		tokenID = req.User.AccessTokenID
	}
	if tokenID != "" && !slices.Contains(req.User.Permissions, "read:notifications") {
		return nil, &apierr.APIError{
			Message:        "The access token must also have the read:notifications permission to receive push notifications.",
			Code:           "READ_NOTIFICATIONS_PERMISSION_REQUIRED",
			ID:             errIDSwReadNotificationsPermissionRequired,
			Kind:           apierr.KindPermission,
			HTTPStatusCode: http.StatusForbidden,
		}
	}

	endpoint, auth, publicKey, sendReadMessage, err := swRegistrationParams(req, true)
	if err != nil {
		return nil, err
	}

	if !sw.IsValidEndpoint(endpoint) {
		return nil, newSwError("Invalid push endpoint.", "INVALID_ENDPOINT", errIDSwInvalidEndpoint)
	}

	service := req.Deps.ServiceWorkers

	exist, err := service.Find(ctx, me.ID, endpoint, auth, publicKey)
	if err != nil {
		return nil, err
	}

	instance, err := meta.Load(ctx, req.Deps.Pool)
	if err != nil {
		return nil, err
	}

	if exist != nil {
		// A different access token that registers the same endpoint takes
		// the subscription over. A native token keeps the existing link.
		if tokenID != "" && (exist.AccessTokenID == nil || *exist.AccessTokenID != tokenID) {
			if err := service.SetAccessToken(ctx, exist.ID, tokenID); err != nil {
				return nil, err
			}
		}
		return map[string]any{
			"state":           "already-subscribed",
			"key":             instance.SwPublicKey,
			"userId":          exist.UserID,
			"endpoint":        exist.Endpoint,
			"sendReadMessage": exist.SendReadMessage,
		}, nil
	}

	created, err := service.Create(ctx, me.ID, endpoint, auth, publicKey, sendReadMessage, tokenID)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"state":           "subscribed",
		"key":             instance.SwPublicKey,
		"userId":          created.UserID,
		"endpoint":        created.Endpoint,
		"sendReadMessage": created.SendReadMessage,
	}, nil
}

// swShowRegistration tells whether the account is registered for the
// notifications of the browser.
//
// The rules are the ones of the upstream sw/show-registration endpoint.
func swShowRegistration(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	endpoint, ok := req.Params.String("endpoint")
	if !ok || endpoint == "" {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.ServiceWorkers

	exist, err := service.FindByEndpoint(ctx, me.ID, endpoint, req.User.AccessTokenID)
	if err != nil {
		return nil, err
	}
	if exist == nil {
		return nil, nil
	}

	return map[string]any{
		"userId":          exist.UserID,
		"endpoint":        exist.Endpoint,
		"sendReadMessage": exist.SendReadMessage,
	}, nil
}

// swUnregister takes the account out of the notifications of the browser.
//
// The rules are the ones of the upstream sw/unregister endpoint: a browser may
// take the subscriptions of every account it holds away, so the endpoint does
// not need an account of its own.
func swUnregister(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	endpoint, auth, publicKey, _, err := swRegistrationParams(req, true)
	if err != nil {
		return nil, err
	}

	var userID string
	if me != nil {
		userID = me.ID
	}

	service := req.Deps.ServiceWorkers

	subscriptions, err := service.FindAll(ctx, userID, endpoint, auth, publicKey)
	if err != nil {
		return nil, err
	}
	if len(subscriptions) == 0 {
		return nil, nil
	}

	if err := service.Delete(ctx, subscriptions); err != nil {
		return nil, err
	}

	return nil, nil
}

// swUpdateRegistration changes the registration of the account for the
// notifications of the browser.
//
// The rules are the ones of the upstream sw/update-registration endpoint: the
// value that is not given stays as it is.
func swUpdateRegistration(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	endpoint, ok := req.Params.String("endpoint")
	if !ok || endpoint == "" {
		return nil, apierr.NewInvalidParam()
	}

	var sendReadMessage *bool
	if raw, present := req.Params["sendReadMessage"]; present {
		value, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		sendReadMessage = &value
	}

	service := req.Deps.ServiceWorkers

	subscription, err := service.FindByEndpoint(ctx, me.ID, endpoint, req.User.AccessTokenID)
	if err != nil {
		return nil, err
	}
	if subscription == nil {
		return nil, newSwError("No such registration.", "NO_SUCH_REGISTRATION", errIDSwNoSuchRegistration)
	}

	if err := service.Update(ctx, subscription, sendReadMessage); err != nil {
		return nil, err
	}

	return map[string]any{
		"userId":          subscription.UserID,
		"endpoint":        subscription.Endpoint,
		"sendReadMessage": subscription.SendReadMessage,
	}, nil
}

// swRegistrationParams reads the parameters of the endpoints of the service
// worker.
//
// The checks are the ones of the upstream backend, which validates the
// parameters with a JSON schema.
func swRegistrationParams(req *api.Request, withSecrets bool) (endpoint, auth, publicKey string, sendReadMessage bool, err error) {
	value, ok := req.Params.String("endpoint")
	if !ok || value == "" {
		return "", "", "", false, apierr.NewInvalidParam()
	}
	endpoint = value

	if withSecrets {
		secret, ok := req.Params.String("auth")
		if !ok || secret == "" {
			return "", "", "", false, apierr.NewInvalidParam()
		}
		auth = secret

		key, ok := req.Params.String("publickey")
		if !ok || key == "" {
			return "", "", "", false, apierr.NewInvalidParam()
		}
		publicKey = key
	}

	if raw, present := req.Params["sendReadMessage"]; present {
		flag, ok := raw.(bool)
		if !ok {
			return "", "", "", false, apierr.NewInvalidParam()
		}
		sendReadMessage = flag
	}

	return endpoint, auth, publicKey, sendReadMessage, nil
}

// newSwError renders an error of the endpoints of the service worker.
func newSwError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
