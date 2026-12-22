/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package auth authenticates API requests.
//
// The rules are the ones of the upstream AuthenticateService
// (packages/backend/src/server/api/AuthenticateService.ts):
//
//   - A token of sixteen characters is the native application token of a
//     user and is looked up in the token column of the user table.
//   - Every other token is looked up in the access_token table, either by
//     its lower cased hash (application tokens) or by the token itself
//     (MiAuth tokens).
package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/throttle"
)

// NativeTokenLength is the length of a native application token.
const NativeTokenLength = 16

// touchWindow is how often the use of a token is written.
//
// The upstream backend writes the moment of the last use on every call. The
// moment is shown to the account that owns the token and to nobody else, and
// a moment that is a window old is the answer the account reads: a token used
// in a burst writes once per window rather than once per call, and a token
// that is used after a pause writes again.
//
// The window is held by the package rather than by the authenticator, because
// the streaming server makes an authenticator per connection
// (internal/server/streaming/server.go) and a window of its own would be
// empty on every connection.
//
// The window holds eight thousand tokens at once, which is the memory of a
// few hundred kilobytes.
var touchWindow = throttle.New(time.Minute, 1<<13)

// ErrAuthenticationFailed is returned when a token cannot be resolved.
var ErrAuthenticationFailed = errors.New("auth: authentication failed")

// ErrAccountSuspended is returned when the token resolves but the account
// behind it is suspended.
//
// The upstream backend refuses every authenticated call of a suspended
// account in ApiCallService (YOUR_ACCOUNT_SUSPENDED), before the endpoint
// runs: the suspension of the account is a property of the caller, not of
// the endpoint.
var ErrAccountSuspended = errors.New("auth: the account is suspended")

// Authenticator resolves bearer tokens into users.
type Authenticator struct {
	queries *sqlc.Queries
}

// New returns an Authenticator that reads from the queries of the compiler.
func New(queries *sqlc.Queries) *Authenticator {
	return &Authenticator{queries: queries}
}

// Authenticate resolves a token.
//
// It returns the authenticated user and, when the token belongs to an access
// token, the access token itself. The access token is nil for native
// application tokens.
func (a *Authenticator) Authenticate(ctx context.Context, token string) (*sqlc.User, *sqlc.AccessToken, error) {
	return a.authenticate(ctx, token, false)
}

// MCPSessionPrefix reserves OAuth sessions for the MCP authorization flow.
const MCPSessionPrefix = "mcp-oauth-"

// IsMCPSession matches the reserved prefix and 32-byte OAuth nonce.
func IsMCPSession(session *string) bool {
	return session != nil && len(*session) == len(MCPSessionPrefix)+base64.RawURLEncoding.EncodedLen(32) &&
		strings.HasPrefix(*session, MCPSessionPrefix)
}

// AuthenticateMCP also accepts tokens issued exclusively for the MCP resource.
func (a *Authenticator) AuthenticateMCP(ctx context.Context, token string) (*sqlc.User, *sqlc.AccessToken, error) {
	return a.authenticate(ctx, token, true)
}

func (a *Authenticator) authenticate(ctx context.Context, token string, mcp bool) (*sqlc.User, *sqlc.AccessToken, error) {
	if token == "" {
		return nil, nil, ErrAuthenticationFailed
	}

	if len(token) == NativeTokenLength {
		user, err := a.userByNativeToken(ctx, token)
		if err != nil {
			return nil, nil, err
		}
		if user == nil {
			return nil, nil, ErrAuthenticationFailed
		}
		if user.IsSuspended {
			return nil, nil, ErrAccountSuspended
		}
		// The date of the last activity is a fact about the account and not
		// a part of the call: a record that cannot be written is a notice in
		// the log rather than an answer that sends a caller away whose
		// credentials are good.
		if err := a.recordLastActiveDate(ctx, user); err != nil {
			slog.Default().Warn("a step after the authentication failed", "step", "record the activity of the user", "error", err)
		}
		return user, nil, nil
	}

	accessToken, err := a.accessToken(ctx, token)
	if err != nil {
		return nil, nil, err
	}
	if accessToken == nil || (!mcp && IsMCPSession(accessToken.Session)) {
		return nil, nil, ErrAuthenticationFailed
	}

	user, err := a.userByID(ctx, accessToken.UserID)
	if err != nil {
		return nil, nil, err
	}
	if user == nil {
		return nil, nil, ErrAuthenticationFailed
	}
	if user.IsSuspended {
		return nil, nil, ErrAccountSuspended
	}

	// The upstream implementation records when the token was used. The
	// record is a fact about the token and not a part of the call: a record
	// that cannot be written is a notice in the log rather than an answer
	// that sends a caller away whose credentials are good, and a caller
	// that is sent away answers with a retry of a call that worked.
	//
	// The record is written once per window rather than once per call: see
	// touchWindow.
	if touchWindow.Allow(accessToken.ID) {
		if err := a.queries.AccessTokenTouch(ctx, accessToken.ID); err != nil {
			slog.Default().Warn("a step after the authentication failed", "step", "record the token usage", "error", err)
		}
	}

	// An access token of an application carries the permissions of that
	// application unless the token itself names the permissions it was
	// granted. The token names them when the client signed in for a part of
	// the permissions of the application, as the clients of the network do,
	// and the permissions of the application are the ceiling it was made
	// with rather than the ones of that sign in.
	if accessToken.AppID != nil {
		app, err := a.app(ctx, *accessToken.AppID)
		if err != nil {
			return nil, nil, err
		}
		if app == nil {
			return nil, nil, ErrAuthenticationFailed
		}
		accessToken.Permission = effectivePermission(accessToken.Permission, app.Permission)
	}

	// The date of the last activity is a fact about the account and not a
	// part of the call, for the reason the record above is.
	if err := a.recordLastActiveDate(ctx, user); err != nil {
		slog.Default().Warn("a step after the authentication failed", "step", "record the activity of the user", "error", err)
	}

	return user, accessToken, nil
}

// effectivePermission is the permission a token carries.
//
// A token that names the permissions it was granted carries them; the
// permissions of the application are the ceiling the token was made under and
// are read only for a token that names none.
func effectivePermission(token, app []string) []string {
	if len(token) > 0 {
		return token
	}
	return app
}

// activityWriteWindow is how often the last activity of an account is
// written.
//
// The online user count reads the accounts active in the last ten minutes, so
// the window stays well inside that period.
const activityWriteWindow = 5 * time.Minute

// recordLastActiveDate records that the user was active.
//
// The date is written at most once per activity window: a request of an active
// user would otherwise write the table on every call, and a longer window
// leaves an active account out of the online user count between two writes.
// The condition is repeated in the statement, so that two requests that reach
// it together cannot move the date backwards. The updated date moves with it,
// because the search of the users reads it and the entity of the upstream
// refreshes it on every update.
func (a *Authenticator) recordLastActiveDate(ctx context.Context, user *sqlc.User) error {
	if sqlc.HasMoment(user.LastActiveDate) && time.Since(sqlc.Moment(user.LastActiveDate)) < activityWriteWindow {
		return nil
	}

	if err := a.queries.UserRecordActive(ctx, user.ID); err != nil {
		return fmt.Errorf("auth: record the activity of the user: %w", err)
	}
	return nil
}

// userByNativeToken looks up a user by the native application token.
func (a *Authenticator) userByNativeToken(ctx context.Context, token string) (*sqlc.User, error) {
	user, err := a.queries.UserOfNativeToken(ctx, &token)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("auth: look up the native token: %w", err)
	}
	return &user, nil
}

// userByID looks up a user by its identifier.
func (a *Authenticator) userByID(ctx context.Context, id string) (*sqlc.User, error) {
	user, err := a.queries.UserOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("auth: look up the user: %w", err)
	}
	return &user, nil
}

// accessToken looks up an access token by its hash or by the token itself.
func (a *Authenticator) accessToken(ctx context.Context, token string) (*sqlc.AccessToken, error) {
	at, err := a.queries.AccessTokenOfToken(ctx, token)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("auth: look up the access token: %w", err)
	}
	return &at, nil
}

// app looks up an application.
func (a *Authenticator) app(ctx context.Context, id string) (*sqlc.App, error) {
	app, err := a.queries.AppOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("auth: look up the app: %w", err)
	}
	return &app, nil
}

// BearerToken extracts the bearer token of a request.
//
// It returns an empty string when the request carries no bearer token.
func BearerToken(header string) string {
	if !strings.HasPrefix(header, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(header[len("Bearer "):])
}
