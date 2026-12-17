/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"

	"github.com/PaloMiku/miuno/internal/core/oauth"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// oauthProviders answers the services an account may sign in with.
func oauthProviders(ctx context.Context, req *api.Request) (any, error) {
	providers, err := req.Deps.OAuth.AvailableProviders(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(providers))
	for i := range providers {
		out = append(out, map[string]any{
			"id":   providers[i].ID,
			"name": providers[i].Name,
			"type": providers[i].Type,
		})
	}

	return out, nil
}

// oauthURL writes the address the browser of an account is sent to.
//
// An account that is signed in may ask for the address of a binding, and the
// visitor asks for the address of a sign in.
func oauthURL(ctx context.Context, req *api.Request) (any, error) {
	provider, _ := req.Params.String("provider")
	binding, _ := req.Params.Bool("binding")

	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	if binding && me == nil {
		return nil, apierr.NewCredentialRequired()
	}

	service := req.Deps.OAuth

	var userID *string
	if me != nil {
		id := me.ID
		userID = &id
	}

	url, err := service.AuthorizeURL(ctx, provider, userID, binding)
	if err != nil {
		if errors.Is(err, oauth.ErrNoSuchProvider) || errors.Is(err, oauth.ErrNotConfigured) {
			return nil, apierr.NewInvalidParamWithReason(err.Error())
		}
		return nil, err
	}

	return map[string]any{"url": url}, nil
}

// oauthBindings answers the marks of the services an account holds.
func oauthBindings(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.OAuth

	bindings, err := service.BindingsOf(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(bindings))
	for i := range bindings {
		out = append(out, map[string]any{
			"id":        bindings[i].ID,
			"provider":  bindings[i].Provider,
			"username":  bindings[i].ProviderUsername,
			"createdAt": bindings[i].CreatedAt,
		})
	}

	return out, nil
}

// oauthUnbind takes a mark of a service away from an account.
func oauthUnbind(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	provider, _ := req.Params.String("provider")

	service := req.Deps.OAuth

	if err := service.Unbind(ctx, me.ID, provider); err != nil {
		if errors.Is(err, oauth.ErrNoSuchBinding) {
			return nil, apierr.NewInvalidParamWithReason("the account holds no mark of the service")
		}
		return nil, err
	}

	return map[string]any{}, nil
}
