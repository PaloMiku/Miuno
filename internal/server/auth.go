/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/auth"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// userContextKey is the key under which the authenticated user is stored in
// the context of a request.
type userContextKey struct{}

// WithUser returns a context that carries the authenticated user.
func WithUser(ctx context.Context, user *api.User) context.Context {
	ctx = context.WithValue(ctx, userContextKey{}, user)

	restricted := false
	if user != nil && user.IsApplication {
		restricted = true
		for _, permission := range user.Permissions {
			if permission == auth.PermissionReadAllNotes {
				restricted = false
				break
			}
		}
	}
	return auth.WithPrivateNotesRestriction(ctx, restricted)
}

// UserFromContext returns the authenticated user of a request, if any.
func UserFromContext(ctx context.Context) *api.User {
	user, _ := ctx.Value(userContextKey{}).(*api.User)
	return user
}

// Authenticator resolves the bearer token of a request.
//
// It is implemented by the auth package of the backend.
type Authenticator interface {
	Authenticate(ctx context.Context, token string) (*sqlc.User, *sqlc.AccessToken, error)
	AuthenticateMCP(ctx context.Context, token string) (*sqlc.User, *sqlc.AccessToken, bool, error)
}

// AuthenticateMiddleware resolves the bearer token of every API request.
//
// A request without a token stays anonymous. A request with a token that
// cannot be resolved is answered with the upstream authentication error, so
// that a client can tell an invalid token from a missing one.
//
// The pages, the static files and the federation routes are not API calls,
// and they do not read the header: a stale token in the browser must not turn
// a page or a document of the instance into a 401. Only the paths under
// api.BasePath are authenticated here.
func (s *Server) AuthenticateMiddleware(authenticator Authenticator) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isAPIPath(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}

			token := auth.BearerToken(r.Header.Get("Authorization"))
			if token == "" {
				next.ServeHTTP(w, r)
				return
			}

			user, accessToken, err := authenticator.Authenticate(r.Context(), token)
			if err != nil {
				if errors.Is(err, auth.ErrAccountSuspended) {
					writeError(w, NewAccountSuspended())
					return
				}
				if !errors.Is(err, auth.ErrAuthenticationFailed) {
					writeError(w, NewInternalError())
					return
				}

				if decision := s.checkFailedAuth(r, "auth"); !decision.Allowed {
					setRetryAfter(w, decision.Reset)
					writeError(w, NewRateLimitExceeded())
					return
				}

				w.Header().Set("WWW-Authenticate",
					`Bearer realm="Misskey", error="invalid_token", error_description="`+
						`Authentication failed. Please ensure your token is correct."`)
				writeError(w, NewAuthenticationFailed())
				return
			}

			caller := CallerOf(user, accessToken)

			ctx := WithUser(r.Context(), caller)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// isAPIPath reports whether a request path belongs to the HTTP API.
func isAPIPath(path string) bool {
	return path == api.BasePath || strings.HasPrefix(path, api.BasePath+"/")
}

// CallerOf renders the caller of a request.
//
// The permissions of an application decide which endpoints it may call, the way
// the upstream backend decides it.
//
// The caller carries no privilege: a role is read from the database, and a
// lookup on the way in would cost a query on every request that carries a
// token, including the ones of the public timelines. The privilege of the
// caller is read by the dispatcher when an endpoint declares one, and by the
// handler of an endpoint that needs the account itself.
func CallerOf(user *sqlc.User, accessToken *sqlc.AccessToken) *api.User {
	caller := &api.User{
		ID:       user.ID,
		Username: user.Username,
	}

	if accessToken != nil {
		caller.IsApplication = true
		caller.Permissions = accessToken.Permission
		caller.AccessTokenID = accessToken.ID
		caller.AccessTokenName = accessToken.Name
		caller.AccessTokenIconURL = accessToken.IconURL
	}

	return caller
}
