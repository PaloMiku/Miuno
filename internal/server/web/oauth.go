/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/PaloMiku/miuno/internal/core/oauth"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// tokenOfBinding answers the token of the account a mark of a service names.
//
// The token is the one the client of the instance signs an account in with,
// and it never leaves the server in an address: the callback writes a ticket
// for it, and the page that the browser is handed to spends the ticket for the
// token (see ticketLifetime).
func tokenOfBinding(ctx context.Context, pool *db.Pool, service *oauth.Service, provider string, identity oauth.Identity) (string, error) {
	userID, err := service.UserIDOf(ctx, provider, identity)
	if err != nil {
		return "", err
	}

	token, err := sqlc.New(pool).UserTokenOf(ctx, userID)
	if err != nil {
		return "", ErrNoSuchBindingToken
	}
	if token == nil || *token == "" {
		return "", ErrNoSuchBindingToken
	}

	return *token, nil
}

// ErrNoSuchBindingToken names an account of the instance that holds no token.
var ErrNoSuchBindingToken = errors.New("oauth: the account of the instance holds no token")

// serveOAuthCallback answers the service that signed an account in.
//
// The service of the sign in answers the browser of the account on this
// address, and the browser is handed to the page of the client that finishes
// the sign in. The client reads the answer of the callback in the address of
// the page, so the callback is never rendered.
func (s *Service) serveOAuthCallback(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")

	redirect := func(values url.Values) {
		address := s.cfg.URL + "/oauth-finish?" + values.Encode()
		// The address may carry a ticket, so no cache of the browser and no
		// proxy of the way may keep it.
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, address, http.StatusFound)
	}

	pool := s.pool()
	if pool == nil {
		redirect(url.Values{"result": {"error"}, "reason": {"unavailable"}})
		return
	}

	service := s.deps.OAuth

	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	if state == "" || code == "" {
		redirect(url.Values{"result": {"error"}, "reason": {"incomplete"}})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	userID, binding, codeVerifier, err := service.TakeState(ctx, state, provider)
	if err != nil {
		if errors.Is(err, oauth.ErrNoSuchState) {
			s.logger.Warn("an answer of a service named a state nobody asked for", "provider", provider)
		}
		redirect(url.Values{"result": {"error"}, "reason": {"state"}})
		return
	}

	identity, err := service.Exchange(ctx, provider, code, codeVerifier)
	if err != nil {
		s.logger.Warn("a service refused the sign in", "provider", provider, "error", err)
		redirect(url.Values{"result": {"error"}, "reason": {"exchange"}})
		return
	}

	if binding {
		if userID == nil {
			redirect(url.Values{"result": {"error"}, "reason": {"signin"}})
			return
		}
		if _, err := service.Bind(ctx, *userID, provider, identity); err != nil {
			s.logger.Warn("a mark of a service was not written", "provider", provider, "error", err)
			redirect(url.Values{"result": {"error"}, "reason": {"bound"}})
			return
		}
		redirect(url.Values{"result": {"bound"}, "provider": {provider}})
		return
	}

	token, err := tokenOfBinding(ctx, pool, service, provider, identity)
	if err != nil {
		if errors.Is(err, oauth.ErrNoSuchBinding) {
			redirect(url.Values{"result": {"unbound"}, "provider": {provider}})
			return
		}
		s.logger.Warn("a sign in of a service failed", "provider", provider, "error", err)
		redirect(url.Values{"result": {"error"}, "reason": {"signin"}})
		return
	}

	ticket, err := s.tickets.issue(token)
	if err != nil {
		s.logger.Warn("a ticket of a sign in was not written", "provider", provider, "error", err)
		redirect(url.Values{"result": {"error"}, "reason": {"signin"}})
		return
	}

	// The address carries the ticket and not the token: it stands in the
	// history of the browser, in the log of the instance and in the `Referer`
	// of the requests of the page.
	redirect(url.Values{"result": {"ok"}, "ticket": {ticket}})
}
